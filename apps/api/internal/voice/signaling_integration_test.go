package voice

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	lkproto "github.com/livekit/protocol/livekit"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/redis/go-redis/v9"
	"github.com/synapse/api/internal/permissions"
)

type liveVoicePermissions struct {
	permissions.Service
	mask atomic.Int64
}

func (p *liveVoicePermissions) ResolveChannelPermissions(context.Context, int64, int64, int64) (permissions.Permission, error) {
	return permissions.Permission(p.mask.Load()), nil
}

func TestLiveKitSignalingAndWebhook(t *testing.T) {
	liveKitURL, webhookAddr := os.Getenv("TEST_VOICE_LIVEKIT_URL"), os.Getenv("TEST_VOICE_WEBHOOK_ADDR")
	if liveKitURL == "" || webhookAddr == "" {
		t.Skip("set TEST_VOICE_LIVEKIT_URL and TEST_VOICE_WEBHOOK_ADDR for a disposable LiveKit instance")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	svc, _, _, _ := voiceFixture()
	p := &liveVoicePermissions{}
	svc.permService = p
	client := NewLiveKitClient("voice-test-key", "voice-test-secret-long-enough-for-livekit", liveKitURL, false)
	svc.lk = client
	var rdb *redis.Client
	if addr := os.Getenv("TEST_VOICE_REDIS_ADDR"); addr != "" {
		rdb = redis.NewClient(&redis.Options{Addr: addr})
		defer rdb.Close()
		svc.repo = NewRepository(rdb)
		workerCtx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { defer close(done); svc.RunAuthorizationReconciliation(workerCtx, rdb) }()
		defer func() { stop(); <-done }()
		// Wait until the permission invalidation listener is subscribed before
		// publishing an event; the sweep is an independent fallback.
		for {
			count, err := rdb.PubSubNumPat(ctx).Result()
			if err != nil {
				t.Fatal(err)
			}
			if count >= 2 {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal("voice invalidation subscriber did not start")
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	p.mask.Store(int64(permissions.VIEW_CHANNEL | permissions.CONNECT | permissions.SPEAK))
	proxy, err := NewSignalProxy(client, svc)
	if err != nil {
		t.Fatal(err)
	}
	joined := make(chan *lkproto.WebhookEvent, 1)
	gin.SetMode(gin.TestMode)
	mux := gin.New()
	mux.GET("/livekit/*path", gin.WrapH(proxy))
	mux.POST("/api/v1/voice/webhook", gin.WrapF(func(w http.ResponseWriter, r *http.Request) {
		event, err := client.VerifyWebhook(r)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if event.Event == "participant_joined" && event.Room != nil && event.Room.Name == RoomName(1, 10) {
			select {
			case joined <- event:
			default:
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	listener, err := net.Listen("tcp", webhookAddr)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(mux)
	server.Listener.Close()
	server.Listener = listener
	server.Start()
	defer server.Close()
	join, err := svc.JoinVoiceChannel(ctx, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Check the browser query-token path against the real upstream before the
	// native SDK tests the bearer-header WebSocket path.
	validateRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/livekit/rtc/validate?access_token="+url.QueryEscape(join.Token), nil)
	if err != nil {
		t.Fatal(err)
	}
	validation, err := http.DefaultClient.Do(validateRequest)
	if err != nil {
		t.Fatal(err)
	}
	validation.Body.Close()
	if validation.StatusCode != http.StatusOK {
		t.Fatalf("valid browser signaling token returned %d", validation.StatusCode)
	}
	room := lksdk.NewRoom(&lksdk.RoomCallback{})
	if err := room.JoinWithContextAndToken(ctx, server.URL+"/livekit", join.Token); err != nil {
		t.Fatalf("LiveKit failed to connect through the signaling proxy: %v", err)
	}
	defer room.Disconnect()
	select {
	case event := <-joined:
		if event.Participant == nil || event.Participant.Identity != "1" {
			t.Fatal("wrong signed participant webhook")
		}
	case <-ctx.Done():
		t.Fatal("LiveKit did not deliver a signed participant_joined webhook")
	}
	participant, err := client.GetParticipant(ctx, RoomName(1, 10), "1")
	if err != nil || participant.Attributes[grantAttribute] == "" {
		t.Fatal("LiveKit participant lost the issued generation")
	}
	// Current permissions are checked on a browser-style signaling URL, even
	// when a token was signed before permission revocation.
	p.mask.Store(int64(permissions.VIEW_CHANNEL))
	response := httptest.NewRecorder()
	proxy.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/livekit/rtc/v1/validate?access_token="+join.Token, nil))
	if response.Code != http.StatusForbidden {
		t.Fatalf("old token validation returned %d", response.Code)
	}
	if rdb == nil {
		if err := svc.reconcileAuthorization(ctx, 1); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := rdb.Publish(ctx, "guild:1", `{"t":"GUILD_MEMBER_REMOVE"}`).Err(); err != nil {
			t.Fatal(err)
		}
	}
	deadline, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	for {
		_, err := client.GetParticipant(deadline, RoomName(1, 10), "1")
		grant, grantErr := svc.grants.Get(deadline, 1, 10, 1)
		if participantMissing(err) && grantErr == nil && grant == nil {
			break
		}
		select {
		case <-deadline.Done():
			t.Fatalf("revocation did not complete from permission invalidation: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
	}
	p.mask.Store(int64(permissions.VIEW_CHANNEL | permissions.CONNECT | permissions.SPEAK))
	request := httptest.NewRequest(http.MethodGet, "/livekit/rtc/validate", nil)
	request.Header.Set("Authorization", "Bearer "+join.Token)
	response = httptest.NewRecorder()
	proxy.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), join.Token) {
		t.Fatal("old generation was reactivated or leaked")
	}
}
