package voice

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	lkproto "github.com/livekit/protocol/livekit"
	"github.com/synapse/api/internal/audit"
	"github.com/synapse/api/internal/channels"
	"github.com/synapse/api/internal/errors"
	"github.com/synapse/api/internal/permissions"
	"github.com/synapse/api/internal/roles"
	"github.com/twitchtv/twirp"
)

// Service is the voice business logic interface.
type Service interface {
	JoinVoiceChannel(ctx context.Context, channelID, userID int64) (*JoinVoiceResponse, error)
	LeaveVoiceChannel(ctx context.Context, channelID, userID int64) error
	GetChannelVoiceStates(ctx context.Context, channelID, userID int64) ([]VoiceState, error)

	// Moderator actions
	ServerMute(ctx context.Context, channelID, actorID, targetID int64, muted bool) error
	ServerDeafen(ctx context.Context, channelID, actorID, targetID int64, deafened bool) error
	DisconnectMember(ctx context.Context, channelID, actorID, targetID int64) error
	MoveMember(ctx context.Context, srcChannelID, dstChannelID, actorID, targetID int64) error

	// LiveKit webhook
	HandleWebhook(r *http.Request) error
}

type service struct {
	repo         Repository
	grants       GrantStore
	cloud        bool
	lk           liveKitRoomService
	channels     channelRepository
	roles        roleRepository
	permService  permissions.Service
	stateTTL     time.Duration
	lkWSURL      string
	auditService audit.Service
}

type channelRepository interface {
	GetByID(context.Context, int64) (*channels.Channel, error)
}

type roleRepository interface {
	GetGuildOwner(context.Context, int64) (int64, error)
	GetMemberRoles(context.Context, int64, int64) ([]roles.Role, error)
}

type liveKitRoomService interface {
	GenerateToken(roomName, identity, generation string, canSpeak, serverMute, serverDeaf bool) (string, error)
	RemoveParticipant(context.Context, string, string) error
	GetParticipant(context.Context, string, string) (*lkproto.ParticipantInfo, error)
	ListRooms(context.Context) ([]*lkproto.Room, error)
	ListParticipants(context.Context, string) ([]*lkproto.ParticipantInfo, error)
	ApplyParticipantPermissions(context.Context, string, string, *lkproto.ParticipantPermission, string) error
	VerifyWebhook(*http.Request) (*lkproto.WebhookEvent, error)
}

// NewService constructs the voice service.
func NewService(
	repo Repository,
	grants GrantStore,
	lk liveKitRoomService,
	cloud bool,
	channelRepo channelRepository,
	roleRepo roleRepository,
	permService permissions.Service,
	stateTTL time.Duration,
	lkWSURL string,
	auditService audit.Service,
) *service {
	return &service{
		repo:         repo,
		grants:       grants,
		cloud:        cloud,
		lk:           lk,
		channels:     channelRepo,
		roles:        roleRepo,
		permService:  permService,
		stateTTL:     stateTTL,
		lkWSURL:      lkWSURL,
		auditService: auditService,
	}
}

// ── Join / Leave ──────────────────────────────────────────────────────────────

func (s *service) JoinVoiceChannel(ctx context.Context, channelID, userID int64) (*JoinVoiceResponse, error) {
	guildID, _, err := s.authorizeChannel(ctx, channelID, userID, permissions.CONNECT)
	if err != nil {
		return nil, err
	}
	ctx, release, err := s.repo.LockParticipant(ctx, guildID, userID)
	if err != nil {
		return nil, err
	}
	defer release()
	// Permissions may have changed while acquiring the participant lease.
	currentGuild, perm, err := s.authorizeChannel(ctx, channelID, userID, permissions.CONNECT)
	if err != nil {
		return nil, err
	}
	if currentGuild != guildID {
		return nil, errors.NewForbidden("voice channel access denied")
	}
	key := participantKey{guildID, channelID, userID}
	previous, err := s.grants.Get(ctx, guildID, channelID, userID)
	if err != nil {
		return nil, errors.NewInternal("could not verify voice credentials")
	}
	if previous != nil && previous.Revoked {
		if err := s.revokeGrant(ctx, key, previous); err != nil {
			return nil, err
		}
		previous = nil
	}
	existing, err := s.repo.GetVoiceState(ctx, guildID, userID)
	if err != nil {
		return nil, errors.NewInternal("could not read voice state")
	}
	var serverMute, serverDeaf bool
	if existing != nil {
		if existing.ChannelID != channelID {
			if err := s.revokeParticipant(ctx, participantKey{guildID, existing.ChannelID, userID}); err != nil {
				return nil, err
			}
		} else {
			serverMute, serverDeaf = existing.ServerMute, existing.ServerDeaf
		}
	}
	room, identity := RoomName(guildID, channelID), strconv.FormatInt(userID, 10)
	// A repeated join must preserve moderation even if Redis missed a webhook.
	participant, err := s.lk.GetParticipant(ctx, room, identity)
	if err != nil && !participantMissing(err) {
		return nil, errors.NewInternal("could not retrieve voice participant")
	}
	if participant != nil && participant.Permission != nil {
		serverMute = !participant.Permission.CanPublish
		serverDeaf = !participant.Permission.CanSubscribe
	}
	canSpeak := permissions.HasPermission(perm, permissions.SPEAK)
	// A join racing a speaking-permission downgrade must not inherit a wider
	// outstanding Cloud grant that the next reconciliation would revoke.
	if s.cloud && !canSpeak && previous != nil && previous.CanSpeak {
		if err := s.revokeGrant(ctx, key, previous); err != nil {
			return nil, err
		}
	}
	// Room management calls may have taken time. Re-check immediately before
	// signing a token instead of reusing the earlier authorization snapshot.
	currentGuild, perm, err = s.authorizeChannel(ctx, channelID, userID, permissions.CONNECT)
	if err != nil {
		return nil, err
	}
	if currentGuild != guildID {
		return nil, errors.NewForbidden("voice channel access denied")
	}
	canSpeak = permissions.HasPermission(perm, permissions.SPEAK)
	grant, err := s.grants.Remember(ctx, Grant{GuildID: guildID, ChannelID: channelID, UserID: userID, CanSpeak: canSpeak && !serverMute})
	if stderrors.Is(err, errGrantRevoking) {
		return nil, errors.NewConflict("voice credential revocation is pending")
	}
	if err != nil {
		return nil, errors.NewInternal("could not register voice credentials")
	}
	token, err := s.lk.GenerateToken(room, identity, grant.Generation, canSpeak, serverMute, serverDeaf)
	if err != nil {
		return nil, errors.NewInternal("could not generate voice token")
	}

	return &JoinVoiceResponse{
		LiveKitURL: s.lkWSURL,
		Token:      token,
		ExpiresIn:  int(tokenTTL.Seconds()),
	}, nil
}

func (s *service) LeaveVoiceChannel(ctx context.Context, channelID, userID int64) error {
	guildID, err := s.voiceChannel(ctx, channelID)
	if err != nil {
		return err
	}
	// Leaving one's own room must remain possible after a permission change.
	ctx, release, err := s.repo.LockParticipant(ctx, guildID, userID)
	if err != nil {
		return err
	}
	defer release()
	return s.revokeParticipant(ctx, participantKey{guildID, channelID, userID})
}

func (s *service) GetChannelVoiceStates(ctx context.Context, channelID, userID int64) ([]VoiceState, error) {
	guildID, _, err := s.authorizeChannel(ctx, channelID, userID, permissions.VIEW_CHANNEL)
	if err != nil {
		return nil, err
	}
	return s.repo.ListChannelVoiceStates(ctx, guildID, channelID)
}

func (s *service) ServerMute(ctx context.Context, channelID, actorID, targetID int64, muted bool) error {
	guildID, err := s.checkModPerm(ctx, channelID, actorID, targetID, permissions.MUTE_MEMBERS)
	if err != nil {
		return err
	}
	ctx, release, err := s.repo.LockParticipant(ctx, guildID, targetID)
	if err != nil {
		return err
	}
	defer release()
	state, err := s.targetVoiceState(ctx, guildID, channelID, targetID)
	if err != nil {
		return err
	}
	state.ServerMute = muted
	if muted {
		state.SelfMute = true
	}
	return s.applyModeration(ctx, state)
}

func (s *service) ServerDeafen(ctx context.Context, channelID, actorID, targetID int64, deafened bool) error {
	guildID, err := s.checkModPerm(ctx, channelID, actorID, targetID, permissions.DEAFEN_MEMBERS)
	if err != nil {
		return err
	}
	ctx, release, err := s.repo.LockParticipant(ctx, guildID, targetID)
	if err != nil {
		return err
	}
	defer release()
	state, err := s.targetVoiceState(ctx, guildID, channelID, targetID)
	if err != nil {
		return err
	}
	state.ServerDeaf = deafened
	if deafened {
		state.SelfDeaf = true
	}
	return s.applyModeration(ctx, state)
}

func (s *service) targetVoiceState(ctx context.Context, guildID, channelID, targetID int64) (*VoiceState, error) {
	state, err := s.repo.GetVoiceState(ctx, guildID, targetID)
	if err != nil {
		return nil, errors.NewInternal("could not read voice state")
	}
	if state != nil && (state.ChannelID != channelID || state.GuildID != guildID || state.UserID != targetID) {
		return nil, errors.NewNotFound("target user is not in this voice channel")
	}
	info, err := s.lk.GetParticipant(ctx, RoomName(guildID, channelID), strconv.FormatInt(targetID, 10))
	if err != nil {
		if participantMissing(err) {
			return nil, errors.NewNotFound("target user is not in this voice channel")
		}
		return nil, errors.NewInternal("could not retrieve voice participant")
	}
	if info == nil {
		return nil, errors.NewNotFound("target user is not in this voice channel")
	}
	state = participantState(guildID, channelID, targetID, info, state)
	// LiveKit is authoritative for enforced moderation permissions.
	if info.Permission != nil {
		state.ServerMute = !info.Permission.CanPublish
		state.ServerDeaf = !info.Permission.CanSubscribe
	}
	return state, nil
}

func (s *service) applyModeration(ctx context.Context, state *VoiceState) error {
	_, perm, err := s.authorizeChannel(ctx, state.ChannelID, state.UserID, permissions.CONNECT)
	if err != nil {
		return err
	}
	metaBytes, _ := json.Marshal(map[string]bool{
		"self_deaf": state.SelfDeaf, "server_mute": state.ServerMute, "server_deaf": state.ServerDeaf,
	})
	room := RoomName(state.GuildID, state.ChannelID)
	identity := strconv.FormatInt(state.UserID, 10)
	if err := s.lk.ApplyParticipantPermissions(ctx, room, identity, participantPermissions(permissions.HasPermission(perm, permissions.SPEAK), state.ServerMute, state.ServerDeaf), string(metaBytes)); err != nil {
		if participantMissing(err) {
			return errors.NewNotFound("target user is not in this voice channel")
		}
		return errors.NewInternal("could not apply voice moderation")
	}
	return s.repo.UpdateChannelVoiceState(ctx, state)
}

func (s *service) disconnectFromLiveKit(ctx context.Context, guildID, channelID, userID int64) error {
	if err := s.lk.RemoveParticipant(ctx, RoomName(guildID, channelID), strconv.FormatInt(userID, 10)); err != nil && !participantMissing(err) {
		return errors.NewInternal("could not disconnect voice participant")
	}
	return nil
}

func (s *service) removeParticipant(ctx context.Context, guildID, channelID, userID int64) error {
	if err := s.disconnectFromLiveKit(ctx, guildID, channelID, userID); err != nil {
		return err
	}
	return s.repo.DeleteVoiceState(ctx, guildID, userID, channelID)
}

func participantMissing(err error) bool {
	var twerr twirp.Error
	return stderrors.As(err, &twerr) && twerr.Code() == twirp.NotFound
}

func (s *service) DisconnectMember(ctx context.Context, channelID, actorID, targetID int64) error {
	guildID, err := s.checkModPerm(ctx, channelID, actorID, targetID, permissions.MOVE_MEMBERS)
	if err != nil {
		return err
	}
	ctx, release, err := s.repo.LockParticipant(ctx, guildID, targetID)
	if err != nil {
		return err
	}
	defer release()
	if _, err := s.targetVoiceState(ctx, guildID, channelID, targetID); err != nil {
		return err
	}
	if err := s.revokeParticipant(ctx, participantKey{guildID, channelID, targetID}); err != nil {
		return err
	}
	if s.auditService != nil {
		_ = s.auditService.NewEntry().Guild(guildID).ActorID(ctx, actorID).
			Action(audit.ActionVoiceDisconnect).
			TargetResource(audit.TargetUser, &targetID, fmt.Sprintf("User %d", targetID)).
			Metadata("channel_id", fmt.Sprintf("%d", channelID)).Log(ctx)
	}
	return nil
}

func (s *service) MoveMember(ctx context.Context, srcChannelID, dstChannelID, actorID, targetID int64) error {
	guildID, err := s.checkModPerm(ctx, srcChannelID, actorID, targetID, permissions.MOVE_MEMBERS)
	if err != nil {
		return err
	}
	ctx, release, err := s.repo.LockParticipant(ctx, guildID, targetID)
	if err != nil {
		return err
	}
	defer release()
	dstGuildID, _, err := s.authorizeChannel(ctx, dstChannelID, actorID, permissions.MOVE_MEMBERS)
	if err != nil {
		return err
	}
	if dstGuildID != guildID || srcChannelID == dstChannelID {
		return errors.NewBadRequest("invalid destination voice channel")
	}
	if _, _, err := s.authorizeChannel(ctx, dstChannelID, targetID, permissions.CONNECT); err != nil {
		return err
	}
	if _, err := s.targetVoiceState(ctx, guildID, srcChannelID, targetID); err != nil {
		return err
	}
	grant, err := s.grants.Get(ctx, guildID, srcChannelID, targetID)
	if err != nil {
		return errors.NewInternal("could not verify voice credentials")
	}
	if grant != nil {
		if err := s.grants.MarkRevoked(ctx, *grant); err != nil {
			return errors.NewInternal("could not revoke voice credentials")
		}
	}
	if err := s.disconnectFromLiveKit(ctx, guildID, srcChannelID, targetID); err != nil {
		return err
	}
	if grant != nil {
		if err := s.grants.Forget(ctx, *grant); err != nil {
			return errors.NewInternal("could not revoke voice credentials")
		}
	}
	if err := s.repo.MoveVoiceState(ctx, guildID, targetID, srcChannelID, dstChannelID); err != nil {
		return err
	}
	if s.auditService != nil {
		_ = s.auditService.NewEntry().Guild(guildID).ActorID(ctx, actorID).
			Action(audit.ActionVoiceMove).
			TargetResource(audit.TargetUser, &targetID, fmt.Sprintf("User %d", targetID)).
			Metadata("from_channel_id", fmt.Sprintf("%d", srcChannelID)).
			Metadata("to_channel_id", fmt.Sprintf("%d", dstChannelID)).Log(ctx)
	}
	return nil
}

// ── LiveKit Webhook ───────────────────────────────────────────────────────────

// HandleWebhook processes an incoming LiveKit webhook from an http.Request.
func (s *service) HandleWebhook(r *http.Request) error {
	event, err := s.lk.VerifyWebhook(r)
	if err != nil {
		return errors.NewBadRequest("invalid webhook signature")
	}

	ctx := r.Context()
	if event.Room == nil || event.Participant == nil {
		return nil
	}

	roomName := event.Room.Name
	guildID, channelID, valid := parseRoomName(roomName)
	if !valid {
		return nil
	}
	userID, err := parseIdentity(event.Participant.Identity)
	if err != nil {
		return nil
	}

	ctx, release, err := s.repo.LockParticipant(ctx, guildID, userID)
	if err != nil {
		// Webhook delivery should retry when a request is updating this participant.
		return errors.NewInternal("could not process voice webhook while updating participant")
	}
	defer release()
	switch event.Event {
	case "participant_joined", "track_published", "track_unpublished", "track_muted", "track_unmuted", "participant_active", "participant_metadata_changed":
		if err := s.syncVoiceState(ctx, guildID, channelID, userID, event.Participant, event.Event == "participant_joined"); err != nil {
			slog.Warn("voice: failed to sync voice state from webhook", "event", event.Event)
			return err
		}

	case "participant_left":
		// LiveKit may already have accepted a new connection with this identity.
		current, err := s.lk.GetParticipant(ctx, roomName, event.Participant.Identity)
		if err != nil && !participantMissing(err) {
			return errors.NewInternal("could not verify voice participant departure")
		}
		if current != nil && (current.Sid != event.Participant.Sid || current.State != lkproto.ParticipantInfo_DISCONNECTED) {
			return nil
		}
		return s.repo.DeleteVoiceState(ctx, guildID, userID, channelID)

	case "room_finished":
		slog.Info("voice: LiveKit room finished", "room", roomName)
	}

	return nil
}

// ── Internals ─────────────────────────────────────────────────────────────────

func (s *service) syncVoiceState(ctx context.Context, guildID, channelID, userID int64, p *lkproto.ParticipantInfo, joining bool) error {
	actualGuild, perm, err := s.authorizeChannel(ctx, channelID, userID, permissions.CONNECT)
	if err != nil {
		var apiErr *errors.APIError
		if !stderrors.As(err, &apiErr) || (apiErr.Status != http.StatusForbidden && apiErr.Status != http.StatusNotFound) {
			// A lookup failure is retryable and does not establish revoked access.
			return err
		}
		return s.revokeParticipant(ctx, participantKey{guildID, channelID, userID})
	}
	if actualGuild != guildID {
		return s.revokeParticipant(ctx, participantKey{guildID, channelID, userID})
	}
	if joining {
		// A delayed join event must not change the permissions of a replacement participant.
		current, err := s.lk.GetParticipant(ctx, RoomName(guildID, channelID), p.Identity)
		if participantMissing(err) || (err == nil && current == nil) {
			return nil
		}
		if err != nil {
			return errors.NewInternal("could not retrieve voice participant")
		}
		if p.Sid != "" && p.Sid != current.Sid {
			return nil
		}
		p = current
		grant, err := s.grants.Get(ctx, guildID, channelID, userID)
		if err != nil {
			return errors.NewInternal("could not verify voice credentials")
		}
		if grant != nil && grant.Revoked {
			return s.revokeGrant(ctx, participantKey{guildID, channelID, userID}, grant)
		}
		if grant == nil || p.Attributes[grantAttribute] != grant.Generation {
			// Do not let a token from an earlier generation rejoin a room.
			return s.removeParticipant(ctx, guildID, channelID, userID)
		}
		if _, err := s.grants.Remember(ctx, Grant{GuildID: guildID, ChannelID: channelID, UserID: userID, CanSpeak: permissions.HasPermission(perm, permissions.SPEAK)}); err != nil {
			return errors.NewInternal("could not retain voice credentials")
		}
	}
	existing, err := s.repo.GetVoiceState(ctx, guildID, userID)
	if err != nil {
		return errors.NewInternal("could not read voice state")
	}
	if existing != nil && existing.ChannelID != channelID {
		if !joining {
			// A delayed event from the previous room must not replace current presence.
			return nil
		}
		existing = nil
	}
	state := participantState(guildID, channelID, userID, p, existing)
	if joining && p.Permission != nil {
		// Keep restrictions already enforced by LiveKit or recorded in Redis.
		state.ServerMute = state.ServerMute || !p.Permission.CanPublish
		state.ServerDeaf = state.ServerDeaf || !p.Permission.CanSubscribe
	}
	desired := participantPermissions(permissions.HasPermission(perm, permissions.SPEAK), state.ServerMute, state.ServerDeaf)
	// Only reconcile privileges on a join. Track and metadata events may carry
	// older permission snapshots and must never undo a moderation action.
	if joining && p.Permission != nil && !sameParticipantPermissions(p.Permission, desired) {
		if err := s.lk.ApplyParticipantPermissions(ctx, RoomName(guildID, channelID), p.Identity, desired, p.Metadata); err != nil {
			if participantMissing(err) {
				return nil
			}
			return errors.NewInternal("could not enforce voice participant permissions")
		}
	}
	if joining {
		return s.repo.UpsertVoiceState(ctx, state)
	}
	// Compare the channel atomically in case the participant moved while processing the event.
	err = s.repo.UpdateChannelVoiceState(ctx, state)
	var apiErr *errors.APIError
	if stderrors.As(err, &apiErr) && apiErr.Status == http.StatusConflict {
		return nil
	}
	return err
}

func participantState(guildID, channelID, userID int64, p *lkproto.ParticipantInfo, existing *VoiceState) *VoiceState {
	// Compute media flags from participant's tracks
	selfMute := true
	video := false
	screenShare := false
	for _, t := range p.Tracks {
		if t.Type == lkproto.TrackType_AUDIO {
			selfMute = t.Muted
		} else if t.Type == lkproto.TrackType_VIDEO {
			if t.Source == lkproto.TrackSource_SCREEN_SHARE {
				screenShare = !t.Muted
			} else {
				video = !t.Muted
			}
		}
	}

	// Compute flags from metadata if present (e.g. self_deaf)
	selfDeaf := false
	if p.Metadata != "" {
		var meta struct {
			SelfMute    *bool `json:"self_mute"`
			SelfDeaf    *bool `json:"self_deaf"`
			Video       *bool `json:"video"`
			ScreenShare *bool `json:"screen_share"`
		}
		if err := json.Unmarshal([]byte(p.Metadata), &meta); err == nil {
			if meta.SelfMute != nil {
				selfMute = *meta.SelfMute
			}
			if meta.SelfDeaf != nil {
				selfDeaf = *meta.SelfDeaf
			}
			if meta.Video != nil {
				video = *meta.Video
			}
			if meta.ScreenShare != nil {
				screenShare = *meta.ScreenShare
			}
		}
	}

	// Preserve existing ServerMute/ServerDeaf
	serverMute := false
	serverDeaf := false
	if p.Permission != nil {
		serverMute = !p.Permission.CanPublish
		serverDeaf = !p.Permission.CanSubscribe
	}
	if existing != nil {
		serverMute = existing.ServerMute
		serverDeaf = existing.ServerDeaf
		if p.Metadata == "" {
			selfDeaf = existing.SelfDeaf
		}
	}

	// Build final VoiceState
	joinedAt := time.Now()
	if p.JoinedAt > 0 {
		joinedAt = time.Unix(p.JoinedAt, 0)
	}

	state := &VoiceState{
		UserID:      userID,
		ChannelID:   channelID,
		GuildID:     guildID,
		SelfMute:    selfMute,
		SelfDeaf:    selfDeaf,
		ServerMute:  serverMute,
		ServerDeaf:  serverDeaf,
		Video:       video,
		ScreenShare: screenShare,
		JoinedAt:    joinedAt,
	}

	return state
}

func (s *service) voiceChannel(ctx context.Context, channelID int64) (int64, error) {
	ch, err := s.channels.GetByID(ctx, channelID)
	if err != nil {
		return 0, errors.NewInternal("could not retrieve voice channel")
	}
	if ch == nil || ch.GuildID == nil || *ch.GuildID <= 0 || ch.Type != 1 || ch.DeletedAt != nil {
		return 0, errors.NewNotFound("voice channel not found")
	}
	return *ch.GuildID, nil
}

func (s *service) authorizeChannel(ctx context.Context, channelID, userID int64, required permissions.Permission) (int64, permissions.Permission, error) {
	guildID, err := s.voiceChannel(ctx, channelID)
	if err != nil {
		return 0, 0, err
	}
	resolved, err := s.permService.ResolveChannelPermissions(ctx, guildID, channelID, userID)
	switch {
	case stderrors.Is(err, permissions.ErrChannelNotFound):
		return 0, 0, errors.NewNotFound("voice channel not found")
	case stderrors.Is(err, permissions.ErrMemberNotFound):
		return 0, 0, errors.NewForbidden("voice channel access denied")
	case err != nil:
		return 0, 0, errors.NewInternal("could not resolve voice permissions")
	case !permissions.HasPermission(resolved, permissions.VIEW_CHANNEL|required):
		return 0, 0, errors.NewForbidden("voice channel access denied")
	}
	return guildID, resolved, nil
}

func (s *service) checkModPerm(ctx context.Context, channelID, actorID, targetID int64, perm permissions.Permission) (int64, error) {
	guildID, _, err := s.authorizeChannel(ctx, channelID, actorID, perm)
	if err != nil {
		return 0, err
	}
	if actorID == targetID {
		return 0, errors.NewForbidden("cannot moderate yourself")
	}
	allowed, err := roles.CanModerateMember(ctx, s.roles, guildID, actorID, targetID)
	if err != nil {
		return 0, errors.NewInternal("could not resolve role hierarchy")
	}
	if !allowed {
		return 0, errors.NewForbidden("cannot moderate someone with equal or higher role hierarchy")
	}
	return guildID, nil
}

func parseIdentity(identity string) (int64, error) {
	id, err := strconv.ParseInt(identity, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != identity {
		return 0, fmt.Errorf("invalid voice participant identity")
	}
	return id, nil
}

func parseRoomName(room string) (guildID, channelID int64, valid bool) {
	_, err := fmt.Sscanf(room, "guild-%d-channel-%d", &guildID, &channelID)
	return guildID, channelID, err == nil && guildID > 0 && channelID > 0 && RoomName(guildID, channelID) == room
}
