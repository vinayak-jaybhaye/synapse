package voice

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	lkproto "github.com/livekit/protocol/livekit"
	"github.com/redis/go-redis/v9"
	"github.com/synapse/api/internal/errors"
	"github.com/synapse/api/internal/events"
	"github.com/synapse/api/internal/permissions"
	"golang.org/x/sync/errgroup"
)

const (
	authorizationSweepInterval    = 15 * time.Second
	authorizationDiscoveryTimeout = 5 * time.Second
	authorizationConcurrency      = 8
)

type participantKey struct{ guildID, channelID, userID int64 }

// RunAuthorizationReconciliation reacts to committed permission mutations and
// periodically checks LiveKit directly to recover from lost invalidations and
// webhooks. Each participant is serialized with token issuance and moderation.
func (s *service) RunAuthorizationReconciliation(ctx context.Context, rdb *redis.Client) {
	ps := rdb.PSubscribe(ctx, "guild:*", "channel:*")
	defer ps.Close()
	messages := ps.ChannelWithSubscriptions()
	ticker := time.NewTicker(authorizationSweepInterval)
	defer ticker.Stop()
	for {
		var guildID int64
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case item, ok := <-messages:
			if !ok {
				// Keep the periodic security checks running even if Redis closes.
				messages = nil
				continue
			}
			switch msg := item.(type) {
			case *redis.Subscription:
				if msg.Kind != "psubscribe" || msg.Count != 1 {
					continue
				}
			case *redis.Message:
				var relevant bool
				guildID, relevant = permissionInvalidation(msg)
				if !relevant {
					continue
				}
			default:
				continue
			}
		}
		// Bound each sweep; unreliable dependencies are retried on the next tick.
		sweepCtx, cancel := context.WithTimeout(ctx, authorizationSweepInterval)
		if err := s.reconcileAuthorization(sweepCtx, guildID); err != nil {
			slog.Warn("voice authorization reconciliation incomplete", "guild_id", guildID)
		}
		cancel()
	}
}

func permissionInvalidation(msg *redis.Message) (int64, bool) {
	kind, rawID, ok := strings.Cut(msg.Channel, ":")
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	var envelope struct {
		Type string          `json:"t"`
		Data json.RawMessage `json:"d"`
	}
	if json.Unmarshal([]byte(msg.Payload), &envelope) != nil {
		return 0, false
	}
	if kind == "channel" && envelope.Type == events.ChannelPermissionsUpdate {
		var data struct {
			GuildID int64 `json:"guild_id,string"`
		}
		if json.Unmarshal(envelope.Data, &data) != nil || data.GuildID <= 0 {
			return 0, true
		}
		return data.GuildID, true
	}
	if kind == "guild" {
		switch envelope.Type {
		case events.GuildRoleCreate, events.GuildRoleUpdate, events.GuildRoleDelete,
			events.GuildMemberAdd, events.GuildMemberUpdate, events.GuildMemberRemove, events.GuildBanAdd,
			events.GuildUpdate, events.ChannelUpdate, events.ChannelDelete:
			return id, true
		}
	}
	return 0, false
}

func (s *service) reconcileAuthorization(ctx context.Context, guildID int64) error {
	// Find outstanding credentials even if their owner has not joined, then
	// discover current participants independently of webhook/Redis presence.
	candidates := make(map[participantKey]struct{})
	// Keep time available for revocations even when enumerating LiveKit rooms stalls.
	discovery, cancelDiscovery := context.WithTimeout(ctx, authorizationDiscoveryTimeout)
	grants, grantErr := s.grants.List(discovery, guildID)
	for _, grant := range grants {
		candidates[participantKey{grant.GuildID, grant.ChannelID, grant.UserID}] = struct{}{}
	}
	rooms, roomErr := s.lk.ListRooms(discovery)
	var failures []error
	failures = append(failures, grantErr, roomErr)
	for _, room := range rooms {
		if discovery.Err() != nil {
			failures = append(failures, discovery.Err())
			break
		}
		if room == nil {
			continue
		}
		guild, channel, valid := parseRoomName(room.Name)
		if !valid || (guildID != 0 && guild != guildID) {
			continue
		}
		participants, err := s.lk.ListParticipants(discovery, room.Name)
		if err != nil && !participantMissing(err) {
			failures = append(failures, err)
			continue
		}
		for _, p := range participants {
			if p == nil {
				continue
			}
			user, err := parseIdentity(p.Identity)
			if err == nil {
				candidates[participantKey{guild, channel, user}] = struct{}{}
			}
		}
	}
	cancelDiscovery()
	// Serialize each member's rooms because the participant lease is scoped to
	// guild/user. Other members can be revoked concurrently with bounded work.
	byMember := make(map[[2]int64][]participantKey)
	for key := range candidates {
		member := [2]int64{key.guildID, key.userID}
		byMember[member] = append(byMember[member], key)
	}
	var group errgroup.Group
	group.SetLimit(authorizationConcurrency)
	for _, keys := range byMember {
		if ctx.Err() != nil {
			failures = append(failures, ctx.Err())
			break
		}
		group.Go(func() error {
			var errs []error
			for _, key := range keys {
				if ctx.Err() != nil {
					return stderrors.Join(append(errs, ctx.Err())...)
				}
				if err := s.reconcileParticipant(ctx, key); err != nil {
					errs = append(errs, err)
				}
			}
			return stderrors.Join(errs...)
		})
	}
	failures = append(failures, group.Wait())
	if guildID == 0 {
		failures = append(failures, s.grants.Expire(ctx))
	}
	return stderrors.Join(failures...)
}

func accessRevoked(err error) bool {
	var apiErr *errors.APIError
	return stderrors.As(err, &apiErr) && (apiErr.Status == http.StatusForbidden || apiErr.Status == http.StatusNotFound)
}

func (s *service) reconcileParticipant(ctx context.Context, key participantKey) error {
	operation, release, err := s.repo.LockParticipant(ctx, key.guildID, key.userID)
	if err != nil {
		// A Redis outage prevents ordinary joins and moderation. An already
		// confirmed revocation still has to stop media; the database marker
		// prevents new credential issuance if Redis recovers during removal.
		var lockErr *errors.APIError
		if stderrors.As(err, &lockErr) && lockErr.Status == http.StatusInternalServerError {
			grant, lookupErr := s.grants.Get(ctx, key.guildID, key.channelID, key.userID)
			if lookupErr == nil && grant != nil && grant.Revoked {
				return s.revokeGrant(ctx, key, grant)
			}
			guildID, _, authErr := s.authorizeChannel(ctx, key.channelID, key.userID, permissions.CONNECT)
			if accessRevoked(authErr) || (authErr == nil && guildID != key.guildID) {
				return s.revokeParticipant(ctx, key)
			}
		}
		return err
	}
	defer release()
	ctx = operation
	grant, grantErr := s.grants.Get(ctx, key.guildID, key.channelID, key.userID)
	if grantErr == nil && grant != nil && grant.Revoked {
		return s.revokeGrant(ctx, key, grant)
	}
	guildID, mask, err := s.authorizeChannel(ctx, key.channelID, key.userID, permissions.CONNECT)
	if err != nil && !accessRevoked(err) {
		return err
	}
	if err != nil || guildID != key.guildID {
		return s.revokeParticipant(ctx, key)
	}
	if grantErr != nil {
		return grantErr
	}
	canSpeak := permissions.HasPermission(mask, permissions.SPEAK)
	room, identity := RoomName(key.guildID, key.channelID), strconv.FormatInt(key.userID, 10)
	participant, err := s.lk.GetParticipant(ctx, room, identity)
	if err != nil && !participantMissing(err) {
		return err
	}
	if participant == nil || participantMissing(err) {
		if s.cloud && grant != nil && grant.CanSpeak && !canSpeak {
			return s.revokeGrant(ctx, key, grant)
		}
		return nil
	}
	// Credentials issued before a revoked generation cannot be used to regain
	// access after a later permission grant, including on LiveKit Cloud.
	if grant == nil || grant.Generation != participant.Attributes[grantAttribute] {
		// A stale connection must not invalidate a newly issued generation.
		return s.removeParticipant(ctx, key.guildID, key.channelID, key.userID)
	}
	if participant.Permission == nil {
		return errors.NewInternal("could not verify voice participant permissions")
	}
	// Cloud's strict cutoff is available only on RemoveParticipant. Disconnect
	// when speech access is reduced if an outstanding token could still publish.
	couldSpeak := participant.Permission.CanPublish && (len(participant.Permission.CanPublishSources) == 0 || slices.Contains(participant.Permission.CanPublishSources, lkproto.TrackSource_MICROPHONE))
	if s.cloud && (grant.CanSpeak || couldSpeak) && !canSpeak {
		return s.revokeGrant(ctx, key, grant)
	}
	serverMute, serverDeaf := !participant.Permission.CanPublish, !participant.Permission.CanSubscribe
	desired := participantPermissions(canSpeak, serverMute, serverDeaf)
	if !sameParticipantPermissions(participant.Permission, desired) {
		if err := s.lk.ApplyParticipantPermissions(ctx, room, identity, desired, participant.Metadata); err != nil {
			if participantMissing(err) {
				return nil
			}
			return err
		}
	}
	// LiveKit can refresh a connected client's token; keep its credential
	// generation revocable after it disconnects, even without a leave webhook.
	_, err = s.grants.Remember(ctx, Grant{GuildID: key.guildID, ChannelID: key.channelID, UserID: key.userID, CanSpeak: canSpeak && !serverMute})
	return err
}

func (s *service) revokeParticipant(ctx context.Context, key participantKey) error {
	grant, lookupErr := s.grants.Get(ctx, key.guildID, key.channelID, key.userID)
	// A verified permission revocation must still remove active media if the
	// credential store is temporarily unavailable.
	if err := s.revokeGrant(ctx, key, grant); err != nil {
		return err
	}
	if lookupErr != nil {
		return errors.NewInternal("could not revoke voice credentials")
	}
	return nil
}

func (s *service) revokeGrant(ctx context.Context, key participantKey, grant *Grant) error {
	// Persist the revocation before contacting LiveKit. Even if the removal
	// fails or permissions are restored, that generation stays invalid.
	var markErr error
	if grant != nil {
		markErr = s.grants.MarkRevoked(ctx, *grant)
	}
	// RemoveParticipant also establishes a Cloud revocation cutoff for tokens
	// belonging to an identity that is currently disconnected.
	if err := s.disconnectFromLiveKit(ctx, key.guildID, key.channelID, key.userID); err != nil {
		return err
	}
	var grantErr error
	if grant != nil {
		grantErr = s.grants.Forget(ctx, *grant)
	}
	presenceErr := s.repo.DeleteVoiceState(ctx, key.guildID, key.userID, key.channelID)
	if markErr != nil || grantErr != nil || presenceErr != nil {
		return errors.NewInternal("could not complete voice credential revocation")
	}
	return nil
}
