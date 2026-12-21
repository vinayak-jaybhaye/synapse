package voice

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	lkproto "github.com/livekit/protocol/livekit"
	"github.com/redis/go-redis/v9"
	apierrors "github.com/synapse/api/internal/errors"
	"github.com/synapse/api/internal/permissions"
)

func TestPermissionInvalidation(t *testing.T) {
	for _, tc := range []struct {
		channel, payload string
		guild            int64
		relevant         bool
	}{
		{"guild:10", `{"t":"GUILD_ROLE_UPDATE"}`, 10, true},
		{"guild:10", `{"t":"GUILD_MEMBER_REMOVE"}`, 10, true},
		{"guild:10", `{"t":"GUILD_BAN_ADD"}`, 10, true},
		{"guild:10", `{"t":"CHANNEL_DELETE"}`, 10, true},
		{"channel:20", `{"t":"CHANNEL_PERMISSIONS_UPDATE","d":{"guild_id":"10"}}`, 10, true},
		{"channel:20", `{"t":"CHANNEL_PERMISSIONS_UPDATE"}`, 0, true},
		{"guild:10", `{"t":"VOICE_STATE_UPDATE"}`, 0, false},
		{"channel:20", `{"t":"MESSAGE_CREATE"}`, 0, false},
	} {
		guild, relevant := permissionInvalidation(&redis.Message{Channel: tc.channel, Payload: tc.payload})
		if guild != tc.guild || relevant != tc.relevant {
			t.Fatalf("incorrect invalidation routing for %s", tc.payload)
		}
	}
}

func TestReconcileVoiceRevokesActiveAndUnredeemedCredentials(t *testing.T) {
	ctx := context.Background()
	for _, active := range []bool{false, true} {
		t.Run(map[bool]string{false: "pending credential", true: "active without Redis presence"}[active], func(t *testing.T) {
			svc, repo, lk, p := voiceFixture()
			p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.CONNECT
			grant, err := svc.grants.Remember(ctx, Grant{GuildID: 1, ChannelID: 10, UserID: 1})
			if err != nil {
				t.Fatal(err)
			}
			if active {
				lk.participant = &lkproto.ParticipantInfo{Identity: "1", Attributes: map[string]string{grantAttribute: grant.Generation}, Permission: participantPermissions(false, false, false)}
				lk.rooms = []*lkproto.Room{{Name: RoomName(1, 10)}}
				lk.participants = []*lkproto.ParticipantInfo{lk.participant}
			}
			p.masks[[2]int64{10, 1}] = permissions.CONNECT // VIEW_CHANNEL revoked
			if err := svc.reconcileAuthorization(ctx, 1); err != nil {
				t.Fatal(err)
			}
			remaining, err := svc.grants.Get(ctx, 1, 10, 1)
			if err != nil || remaining != nil || lk.removals != 1 || repo.deletes != 1 || lk.room != RoomName(1, 10) {
				t.Fatal("revocation did not remove media and outstanding credentials")
			}
		})
	}
}

func TestReconcileVoiceSpeakerPermission(t *testing.T) {
	ctx := context.Background()
	for _, cloud := range []bool{false, true} {
		t.Run(map[bool]string{false: "self-hosted updates media", true: "cloud revokes old speaking credentials"}[cloud], func(t *testing.T) {
			svc, _, lk, p := voiceFixture()
			svc.cloud = cloud
			grant, err := svc.grants.Remember(ctx, Grant{GuildID: 1, ChannelID: 10, UserID: 1, CanSpeak: true})
			if err != nil {
				t.Fatal(err)
			}
			lk.participant = &lkproto.ParticipantInfo{Identity: "1", Attributes: map[string]string{grantAttribute: grant.Generation}, Permission: participantPermissions(true, false, true)}
			p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.CONNECT
			if err := svc.reconcileAuthorization(ctx, 0); err != nil {
				t.Fatal(err)
			}
			if cloud {
				if lk.removals != 1 || lk.updates != 0 {
					t.Fatal("cloud speaking grant was not revoked")
				}
			} else if lk.removals != 0 || lk.updates != 1 || lk.permission.CanSubscribe || !lk.permission.CanPublish || len(lk.permission.CanPublishSources) != 2 {
				t.Fatal("speaking restriction did not preserve deafen and video")
			}
		})
	}
}

func TestReconcileVoiceRetriesAndContinues(t *testing.T) {
	ctx := context.Background()
	svc, repo, lk, p := voiceFixture()
	grant, err := svc.grants.Remember(ctx, Grant{GuildID: 1, ChannelID: 10, UserID: 1})
	if err != nil {
		t.Fatal(err)
	}
	client := &LiveKitClient{apiKey: "test-key", apiSecret: "test-secret-for-voice-token"}
	token, err := client.GenerateToken(RoomName(1, 10), "1", grant.Generation, false, false, false)
	if err != nil {
		t.Fatal(err)
	}
	p.err = errors.New("database unavailable")
	svc.permService = p
	if err := svc.reconcileAuthorization(ctx, 0); err == nil || lk.removals != 0 {
		t.Fatal("permission lookup failure removed a participant")
	}
	p.err = nil
	svc.permService = p
	lk.err = errors.New("room service unavailable")
	if err := svc.reconcileAuthorization(ctx, 0); err == nil {
		t.Fatal("expected retryable removal failure")
	}
	remaining, _ := svc.grants.Get(ctx, 1, 10, 1)
	if remaining == nil || !remaining.Revoked || remaining.Generation != grant.Generation || repo.deletes != 0 {
		t.Fatal("failed revocation discarded its retry record")
	}
	p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.CONNECT
	if status := svc.authorizeSignal(ctx, client, token); status != http.StatusForbidden {
		t.Fatal("permission regrant reactivated pending credentials")
	}
	if resp, err := svc.JoinVoiceChannel(ctx, 10, 1); err == nil || resp != nil {
		t.Fatal("join issued credentials before pending revocation completed")
	}
	lk.err = nil
	if err := svc.reconcileAuthorization(ctx, 0); err != nil {
		t.Fatal(err)
	}
	remaining, _ = svc.grants.Get(ctx, 1, 10, 1)
	if remaining != nil || lk.removals != 3 {
		t.Fatal("retry did not complete revocation")
	}
	newJoin, err := svc.JoinVoiceChannel(ctx, 10, 1)
	if err != nil || svc.authorizeSignal(ctx, client, newJoin.Token) != http.StatusOK || svc.authorizeSignal(ctx, client, token) != http.StatusForbidden {
		t.Fatal("new authorization did not rotate credential generation")
	}
}

func TestRevocationDuringRedisOutage(t *testing.T) {
	ctx := context.Background()
	svc, repo, lk, p := voiceFixture()
	if _, err := svc.grants.Remember(ctx, Grant{GuildID: 1, ChannelID: 10, UserID: 1}); err != nil {
		t.Fatal(err)
	}
	repo.lockErr = apierrors.NewConflict("participant busy")
	if err := svc.reconcileAuthorization(ctx, 1); err == nil || lk.removals != 0 {
		t.Fatal("reconciler bypassed an active lease")
	}
	repo.lockErr = apierrors.NewInternal("redis unavailable")
	repo.deleteErr = errors.New("redis unavailable")
	p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.CONNECT
	if err := svc.reconcileAuthorization(ctx, 1); err == nil || lk.removals != 0 {
		t.Fatal("Redis outage disconnected an authorized participant")
	}
	p.masks[[2]int64{10, 1}] = 0
	if err := svc.reconcileAuthorization(ctx, 1); err == nil || lk.removals != 1 {
		t.Fatal("confirmed revocation did not disconnect during Redis outage")
	}
	if grant, err := svc.grants.Get(ctx, 1, 10, 1); err != nil || grant != nil {
		t.Fatal("Redis outage preserved revoked credentials")
	}
}

func TestSignalRejectsRevokedAndOutdatedTokens(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, p := voiceFixture()
	client := &LiveKitClient{apiKey: "test-key", apiSecret: "test-secret-for-voice-token"}
	p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.CONNECT | permissions.SPEAK
	join, err := svc.JoinVoiceChannel(ctx, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	check := func(token string, status int) {
		t.Helper()
		if got := svc.authorizeSignal(ctx, client, token); got != status {
			t.Fatalf("signal authorization returned %d, expected %d", got, status)
		}
	}
	check(join.Token, 200)
	repo.state = &VoiceState{GuildID: 1, ChannelID: 10, UserID: 1, ServerMute: true}
	check(join.Token, 403)
	repo.state.ServerMute = false
	repo.state.ServerDeaf = true
	check(join.Token, 403)
	repo.state = nil
	p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.CONNECT
	check(join.Token, 403) // stale microphone grant
	p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL
	check(join.Token, 403)
	if err := svc.reconcileAuthorization(ctx, 1); err != nil {
		t.Fatal(err)
	}
	p.masks[[2]int64{10, 1}] = permissions.VIEW_CHANNEL | permissions.CONNECT | permissions.SPEAK
	check(join.Token, 403) // regrant does not reactivate the old generation
	newJoin, err := svc.JoinVoiceChannel(ctx, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	check(newJoin.Token, 200)
	check(join.Token, 403)
	check("invalid.jwt", 401)
}

func TestSignalProxyRejectsUntrustedRequests(t *testing.T) {
	svc, _, _, _ := voiceFixture()
	client := &LiveKitClient{apiKey: "test-key", apiSecret: "test-secret-for-voice-token", wsURL: "ws://127.0.0.1:1"}
	proxy, err := NewSignalProxy(client, svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, header string
		status               int
	}{
		{"GET", "/livekit/twirp/livekit.RoomService/ListRooms", "", 404},
		{"POST", "/livekit/rtc", "", 405},
		{"GET", "/livekit/rtc?access_token=one&access_token=two", "", 401},
		{"GET", "/livekit/rtc?access_token=one", "Bearer two", 401},
		{"GET", "/livekit/rtc", "Bearer invalid", 401},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		res := httptest.NewRecorder()
		proxy.ServeHTTP(res, req)
		if res.Code != tc.status {
			t.Fatalf("%s %s returned %d", tc.method, tc.path, res.Code)
		}
	}
	if got := signalToken(httptest.NewRequest(http.MethodGet, "/livekit/rtc?access_token=fixture", nil)); got != "fixture" {
		t.Fatal("browser token extraction failed")
	}
	req := httptest.NewRequest(http.MethodGet, "/livekit/rtc", nil)
	req.Header.Set("Authorization", "Bearer fixture")
	if signalToken(req) != "fixture" {
		t.Fatal("native token extraction failed")
	}
}
