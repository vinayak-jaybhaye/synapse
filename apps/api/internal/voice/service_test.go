package voice

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/livekit/protocol/auth"
	lkproto "github.com/livekit/protocol/livekit"
	"github.com/synapse/api/internal/channels"
	apierrors "github.com/synapse/api/internal/errors"
	"github.com/synapse/api/internal/permissions"
	"github.com/synapse/api/internal/roles"
	"github.com/twitchtv/twirp"
)

type testChannels map[int64]*channels.Channel

func (r testChannels) GetByID(_ context.Context, id int64) (*channels.Channel, error) {
	return r[id], nil
}

type testPermissions struct {
	permissions.Service
	masks map[[2]int64]permissions.Permission
	err   error
}

func (p testPermissions) ResolveChannelPermissions(_ context.Context, _, channelID, userID int64) (permissions.Permission, error) {
	if p.err != nil {
		return 0, p.err
	}
	return p.masks[[2]int64{channelID, userID}], nil
}

type testRoles struct {
	owner     int64
	positions map[int64]int
}

func (r testRoles) GetGuildOwner(context.Context, int64) (int64, error) { return r.owner, nil }
func (r testRoles) GetMemberRoles(_ context.Context, _, user int64) ([]roles.Role, error) {
	return []roles.Role{{Position: r.positions[user]}}, nil
}

type testRepository struct {
	Repository
	state                                *VoiceState
	lockErr, deleteErr                   error
	reads, writes, lists, deletes, moves int
}

func (r *testRepository) LockParticipant(ctx context.Context, _, _ int64) (context.Context, func(), error) {
	if r.lockErr != nil {
		return nil, nil, r.lockErr
	}
	return ctx, func() {}, nil
}
func (r *testRepository) GetVoiceState(context.Context, int64, int64) (*VoiceState, error) {
	r.reads++
	return r.state, nil
}
func (r *testRepository) ListChannelVoiceStates(context.Context, int64, int64) ([]VoiceState, error) {
	r.lists++
	return nil, nil
}
func (r *testRepository) UpsertVoiceState(_ context.Context, state *VoiceState) error {
	r.writes++
	r.state = state
	return nil
}
func (r *testRepository) UpdateChannelVoiceState(_ context.Context, state *VoiceState) error {
	r.writes++
	r.state = state
	return nil
}
func (r *testRepository) DeleteVoiceState(context.Context, int64, int64, int64) error {
	r.deletes++
	return r.deleteErr
}
func (r *testRepository) MoveVoiceState(context.Context, int64, int64, int64, int64) error {
	r.moves++
	return nil
}

type testGrants struct {
	mu   sync.Mutex
	rows map[participantKey]Grant
	err  error
}

func (r *testGrants) Remember(_ context.Context, grant Grant) (Grant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return Grant{}, r.err
	}
	key := participantKey{grant.GuildID, grant.ChannelID, grant.UserID}
	if old, found := r.rows[key]; found {
		if old.Revoked {
			return Grant{}, errGrantRevoking
		}
		grant.Generation = old.Generation
		grant.CanSpeak = grant.CanSpeak || old.CanSpeak
	} else {
		grant.Generation = uuid.NewString()
	}
	r.rows[key] = grant
	return grant, nil
}
func (r *testGrants) Get(_ context.Context, guild, channel, user int64) (*Grant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return nil, r.err
	}
	if grant, found := r.rows[participantKey{guild, channel, user}]; found {
		return &grant, nil
	}
	return nil, nil
}
func (r *testGrants) List(_ context.Context, guild int64) ([]Grant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return nil, r.err
	}
	var grants []Grant
	for _, g := range r.rows {
		if guild == 0 || guild == g.GuildID {
			grants = append(grants, g)
		}
	}
	return grants, nil
}
func (r *testGrants) MarkRevoked(_ context.Context, grant Grant) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	key := participantKey{grant.GuildID, grant.ChannelID, grant.UserID}
	if current, ok := r.rows[key]; ok && current.Generation == grant.Generation {
		current.Revoked = true
		r.rows[key] = current
	}
	return nil
}
func (r *testGrants) Forget(_ context.Context, grant Grant) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := participantKey{grant.GuildID, grant.ChannelID, grant.UserID}
	if current, ok := r.rows[key]; ok && current.Generation == grant.Generation {
		delete(r.rows, key)
	}
	return nil
}
func (r *testGrants) Expire(context.Context) error { return nil }

type testLiveKit struct {
	participant                     *lkproto.ParticipantInfo
	webhook                         *lkproto.WebhookEvent
	gets, tokens, updates, removals int
	room                            string
	rooms                           []*lkproto.Room
	participants                    []*lkproto.ParticipantInfo
	permission                      *lkproto.ParticipantPermission
	err                             error
}

func (l *testLiveKit) GenerateToken(room, identity, generation string, speak, muted, deafened bool) (string, error) {
	l.tokens++
	l.room = room
	l.permission = participantPermissions(speak, muted, deafened)
	return (&LiveKitClient{apiKey: "test-key", apiSecret: "test-secret-for-voice-token"}).GenerateToken(room, identity, generation, speak, muted, deafened)
}
func (l *testLiveKit) GetParticipant(_ context.Context, room, _ string) (*lkproto.ParticipantInfo, error) {
	l.gets++
	l.room = room
	if l.participant == nil {
		return nil, twirp.NotFoundError("participant missing")
	}
	return l.participant, nil
}
func (l *testLiveKit) ApplyParticipantPermissions(_ context.Context, room, _ string, perm *lkproto.ParticipantPermission, _ string) error {
	l.updates++
	l.room = room
	l.permission = perm
	return l.err
}
func (l *testLiveKit) RemoveParticipant(_ context.Context, room, _ string) error {
	l.removals++
	l.room = room
	return l.err
}
func (l *testLiveKit) ListRooms(context.Context) ([]*lkproto.Room, error) { return l.rooms, nil }
func (l *testLiveKit) ListParticipants(context.Context, string) ([]*lkproto.ParticipantInfo, error) {
	return l.participants, nil
}
func (l *testLiveKit) VerifyWebhook(*http.Request) (*lkproto.WebhookEvent, error) {
	return l.webhook, nil
}

func voiceFixture() (*service, *testRepository, *testLiveKit, testPermissions) {
	guild, otherGuild := int64(1), int64(2)
	chs := testChannels{10: {ID: 10, GuildID: &guild, Type: 1}, 11: {ID: 11, GuildID: &guild, Type: 1}, 12: {ID: 12, GuildID: &guild, Type: 0}, 13: {ID: 13, Type: 3}, 14: {ID: 14, GuildID: &otherGuild, Type: 1}}
	p := testPermissions{masks: map[[2]int64]permissions.Permission{}}
	repo, lk := &testRepository{}, &testLiveKit{}
	svc := &service{repo: repo, grants: &testGrants{rows: make(map[participantKey]Grant)}, lk: lk, channels: chs, permService: p, roles: testRoles{owner: 99, positions: map[int64]int{1: 5, 2: 2, 3: 5, 4: 7}}}
	return svc, repo, lk, p
}
func expectStatus(t *testing.T, err error, status int) {
	t.Helper()
	var apiErr *apierrors.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != status {
		t.Fatalf("want HTTP %d, got %v", status, err)
	}
}
func TestVoiceJoinAndListAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		channel                int64
		mask                   permissions.Permission
		err                    error
		joinStatus, listStatus int
	}{
		{"hidden with connect", 10, permissions.CONNECT, nil, 403, 403},
		{"view only", 10, permissions.VIEW_CHANNEL, nil, 403, 200},
		{"visible and connect", 10, permissions.VIEW_CHANNEL | permissions.CONNECT, nil, 200, 200},
		{"nonmember", 10, 0, permissions.ErrMemberNotFound, 403, 403},
		{"text", 12, permissions.ADMINISTRATOR, nil, 404, 404},
		{"dm", 13, permissions.ADMINISTRATOR, nil, 404, 404},
		{"missing", 15, permissions.ADMINISTRATOR, nil, 404, 404},
		{"lookup failure", 10, 0, errors.New("db failure"), 500, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, lk, p := voiceFixture()
			p.masks[[2]int64{tc.channel, 1}] = tc.mask
			p.err = tc.err
			svc.permService = p
			resp, err := svc.JoinVoiceChannel(context.Background(), tc.channel, 1)
			if tc.joinStatus == 200 {
				if err != nil || resp == nil || lk.tokens != 1 {
					t.Fatalf("join failed: %v", err)
				}
			} else {
				expectStatus(t, err, tc.joinStatus)
				if resp != nil || lk.tokens != 0 || lk.gets != 0 || repo.reads != 0 {
					t.Fatal("denied join accessed voice resources")
				}
			}
			_, err = svc.GetChannelVoiceStates(context.Background(), tc.channel, 1)
			if tc.listStatus == 200 {
				if err != nil || repo.lists != 1 {
					t.Fatalf("list failed: %v", err)
				}
			} else {
				expectStatus(t, err, tc.listStatus)
				if repo.lists != 0 {
					t.Fatal("denied listing accessed repository")
				}
			}
		})
	}
}
func TestLiveKitJoinTokenPermissions(t *testing.T) {
	for _, tc := range []struct {
		name              string
		speak, mute, deaf bool
	}{{"listener", false, false, false}, {"speaker", true, false, false}, {"moderated", true, true, true}, {"moderated listener", false, true, false}} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, lk, p := voiceFixture()
			p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.CONNECT
			if tc.speak {
				p.masks[[2]int64{10, 1}] |= permissions.SPEAK
			}
			lk.participant = &lkproto.ParticipantInfo{Permission: participantPermissions(tc.speak, tc.mute, tc.deaf)}
			resp, err := svc.JoinVoiceChannel(context.Background(), 10, 1)
			if err != nil {
				t.Fatal(err)
			}
			verifier, err := auth.ParseAPIToken(resp.Token)
			if err != nil {
				t.Fatal(err)
			}
			_, claims, err := verifier.Verify("test-secret-for-voice-token")
			if err != nil {
				t.Fatal(err)
			}
			grant := claims.Video
			if claims.Identity != "1" || !grant.RoomJoin || grant.Room != RoomName(1, 10) || grant.RoomAdmin || grant.GetCanPublishData() {
				t.Fatal("incorrect room grant")
			}
			if tc.mute && len(grant.CanPublishSources) != 0 {
				t.Fatal("muted participant has an explicit publish source grant")
			}
			if grant.GetCanPublishSource(lkproto.TrackSource_MICROPHONE) != (tc.speak && !tc.mute) || grant.GetCanPublishSource(lkproto.TrackSource_SCREEN_SHARE_AUDIO) != (tc.speak && !tc.mute) || grant.GetCanPublishSource(lkproto.TrackSource_CAMERA) != !tc.mute || grant.GetCanSubscribe() != !tc.deaf {
				t.Fatal("incorrect media grant")
			}
		})
	}
}
func TestModeratorAuthorization(t *testing.T) {
	modPerm := permissions.VIEW_CHANNEL | permissions.MUTE_MEMBERS | permissions.DEAFEN_MEMBERS | permissions.MOVE_MEMBERS
	for _, tc := range []struct {
		name                         string
		actor, target, actualChannel int64
		mask                         permissions.Permission
		status                       int
	}{
		{"hidden channel", 1, 2, 10, permissions.MUTE_MEMBERS | permissions.DEAFEN_MEMBERS | permissions.MOVE_MEMBERS, 403},
		{"missing moderation permission", 1, 2, 10, permissions.VIEW_CHANNEL, 403},
		{"other channel", 1, 2, 11, modPerm, 404},
		{"equal rank", 1, 3, 10, modPerm, 403},
		{"higher rank", 1, 4, 10, modPerm, 403},
		{"owner protected", 1, 99, 10, permissions.ADMINISTRATOR, 403},
		{"self", 99, 99, 10, permissions.ADMINISTRATOR, 403},
		{"allowed", 1, 2, 10, modPerm, 200},
		{"owner", 99, 4, 10, permissions.ADMINISTRATOR, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, action := range []string{"mute", "deafen", "disconnect"} {
				svc, repo, lk, p := voiceFixture()
				p.masks[[2]int64{10, tc.actor}] = tc.mask
				if tc.actor != tc.target {
					p.masks[[2]int64{10, tc.target}] = permissions.VIEW_CHANNEL | permissions.CONNECT
				}
				repo.state = &VoiceState{GuildID: 1, ChannelID: tc.actualChannel, UserID: tc.target}
				lk.participant = &lkproto.ParticipantInfo{Permission: participantPermissions(false, false, false)}
				var err error
				switch action {
				case "mute":
					err = svc.ServerMute(context.Background(), 10, tc.actor, tc.target, false)
				case "deafen":
					err = svc.ServerDeafen(context.Background(), 10, tc.actor, tc.target, false)
				case "disconnect":
					err = svc.DisconnectMember(context.Background(), 10, tc.actor, tc.target)
				}
				if tc.status != 200 {
					expectStatus(t, err, tc.status)
					if lk.updates+lk.removals+repo.writes+repo.deletes != 0 {
						t.Fatal("denied moderation changed voice state")
					}
					continue
				}
				if err != nil || lk.room != RoomName(1, 10) {
					t.Fatalf("%s failed: %v", action, err)
				}
				if action == "disconnect" {
					if lk.removals != 1 || repo.deletes != 1 {
						t.Fatal("disconnect did not remove participant")
					}
				} else if lk.updates != 1 || repo.writes != 1 || len(lk.permission.CanPublishSources) != 2 {
					t.Fatal("moderation did not preserve SPEAK restriction")
				}
			}
		})
	}
}
func TestVoiceMoveDestinationAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name          string
		dst           int64
		actor, target permissions.Permission
		status        int
	}{
		{"actor hidden", 11, permissions.MOVE_MEMBERS, permissions.VIEW_CHANNEL | permissions.CONNECT, 403},
		{"target hidden", 11, permissions.VIEW_CHANNEL | permissions.MOVE_MEMBERS, permissions.CONNECT, 403},
		{"other guild", 14, permissions.ADMINISTRATOR, permissions.ADMINISTRATOR, 400},
		{"text", 12, permissions.ADMINISTRATOR, permissions.ADMINISTRATOR, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, lk, p := voiceFixture()
			p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.MOVE_MEMBERS
			p.masks[[2]int64{tc.dst, 1}] = tc.actor
			p.masks[[2]int64{tc.dst, 2}] = tc.target
			expectStatus(t, svc.MoveMember(context.Background(), 10, tc.dst, 1, 2), tc.status)
			if lk.removals != 0 || repo.moves != 0 {
				t.Fatal("denied move changed state")
			}
		})
	}
}
func TestVoiceWebhookRejectsRevokedAccess(t *testing.T) {
	svc, repo, lk, p := voiceFixture()
	p.masks[[2]int64{10, 1}] = permissions.CONNECT
	lk.webhook = &lkproto.WebhookEvent{Event: "participant_joined", Room: &lkproto.Room{Name: RoomName(1, 10)}, Participant: &lkproto.ParticipantInfo{Identity: "1"}}
	if err := svc.HandleWebhook(httptest.NewRequest(http.MethodPost, "/voice/webhook", nil)); err != nil {
		t.Fatal(err)
	}
	if lk.removals != 1 || repo.writes != 0 || repo.deletes != 1 {
		t.Fatal("revoked participant was not removed")
	}
}

func TestModerationFailureDoesNotChangePresence(t *testing.T) {
	svc, repo, lk, p := voiceFixture()
	p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.MUTE_MEMBERS | permissions.MOVE_MEMBERS
	p.masks[[2]int64{10, 2}] = permissions.VIEW_CHANNEL | permissions.CONNECT | permissions.SPEAK
	repo.state = &VoiceState{GuildID: 1, ChannelID: 10, UserID: 2}
	lk.participant = &lkproto.ParticipantInfo{Permission: participantPermissions(true, false, false)}
	lk.err = errors.New("room service unavailable")
	expectStatus(t, svc.ServerMute(context.Background(), 10, 1, 2, true), 500)
	expectStatus(t, svc.DisconnectMember(context.Background(), 10, 1, 2), 500)
	if repo.writes != 0 || repo.deletes != 0 || repo.state.ServerMute {
		t.Fatal("failed moderation changed stored presence")
	}
}

func TestVoiceWebhookRestrictsPreviouslyIssuedToken(t *testing.T) {
	svc, repo, lk, p := voiceFixture()
	p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.CONNECT
	grant, err := svc.grants.Remember(context.Background(), Grant{GuildID: 1, ChannelID: 10, UserID: 1, CanSpeak: true})
	if err != nil {
		t.Fatal(err)
	}
	lk.participant = &lkproto.ParticipantInfo{Identity: "1", Sid: "PA_current", Permission: participantPermissions(true, false, false), Attributes: map[string]string{grantAttribute: grant.Generation}}
	lk.webhook = &lkproto.WebhookEvent{Event: "participant_joined", Room: &lkproto.Room{Name: RoomName(1, 10)}, Participant: lk.participant}
	if err := svc.HandleWebhook(httptest.NewRequest(http.MethodPost, "/voice/webhook", nil)); err != nil {
		t.Fatal(err)
	}
	if lk.updates != 1 || len(lk.permission.CanPublishSources) != 2 || repo.writes != 1 {
		t.Fatal("join webhook failed to restrict outdated media grant")
	}
}

func TestVoiceWebhookLookupFailureDoesNotDisconnect(t *testing.T) {
	svc, repo, lk, p := voiceFixture()
	p.err = errors.New("database unavailable")
	svc.permService = p
	lk.webhook = &lkproto.WebhookEvent{Event: "track_muted", Room: &lkproto.Room{Name: RoomName(1, 10)}, Participant: &lkproto.ParticipantInfo{Identity: "1"}}
	expectStatus(t, svc.HandleWebhook(httptest.NewRequest(http.MethodPost, "/voice/webhook", nil)), 500)
	if lk.removals != 0 || repo.deletes != 0 || repo.writes != 0 {
		t.Fatal("lookup failure changed participant access or presence")
	}
}

func TestVoiceWebhookIgnoresPreviousRoomEvent(t *testing.T) {
	svc, repo, lk, p := voiceFixture()
	p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.CONNECT
	repo.state = &VoiceState{GuildID: 1, ChannelID: 11, UserID: 1}
	lk.webhook = &lkproto.WebhookEvent{Event: "track_muted", Room: &lkproto.Room{Name: RoomName(1, 10)}, Participant: &lkproto.ParticipantInfo{Identity: "1"}}
	if err := svc.HandleWebhook(httptest.NewRequest(http.MethodPost, "/voice/webhook", nil)); err != nil {
		t.Fatal(err)
	}
	if repo.writes != 0 || repo.state.ChannelID != 11 {
		t.Fatal("previous room event replaced current room state")
	}
}

func TestVoiceWebhookIgnoresPreviousConnectionDeparture(t *testing.T) {
	svc, repo, lk, _ := voiceFixture()
	lk.participant = &lkproto.ParticipantInfo{Identity: "1", Sid: "PA_current"}
	lk.webhook = &lkproto.WebhookEvent{Event: "participant_left", Room: &lkproto.Room{Name: RoomName(1, 10)}, Participant: &lkproto.ParticipantInfo{Identity: "1", Sid: "PA_previous"}}
	if err := svc.HandleWebhook(httptest.NewRequest(http.MethodPost, "/voice/webhook", nil)); err != nil {
		t.Fatal(err)
	}
	if repo.deletes != 0 {
		t.Fatal("departure deleted replacement participant")
	}
}
