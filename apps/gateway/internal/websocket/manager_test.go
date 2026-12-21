package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/redis/go-redis/v9"
	"github.com/synapse/permissions"
	"github.com/synapse/ratelimit"
)

type typingPublishRecorder struct {
	calls [][]any
}

func (r *typingPublishRecorder) DialHook(next redis.DialHook) redis.DialHook { return next }
func (r *typingPublishRecorder) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (r *typingPublishRecorder) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() == "publish" {
			r.calls = append(r.calls, cmd.Args())
			cmd.(*redis.IntCmd).SetVal(1)
			return nil
		}
		return next(ctx, cmd)
	}
}

func TestTypingStartChecksCurrentAuthorization(t *testing.T) {
	view := int64(permissions.VIEW_CHANNEL)
	send := int64(permissions.SEND_MESSAGES)
	for _, tc := range []struct {
		name       string
		rows       *sqlmock.Rows
		queryError error
		published  bool
	}{
		{"text with view and send", snapshotRows().AddRow(1, 456, 100, false, view|send, 0, 0, 0, 0), nil, true},
		{"view only", snapshotRows().AddRow(1, 456, 100, false, view, 0, 0, 0, 0), nil, false},
		{"send only", snapshotRows().AddRow(1, 456, 100, false, send, 0, 0, 0, 0), nil, false},
		{"revoked view before invalidation", snapshotRows().AddRow(1, 456, 100, false, view|send, 0, view, 0, 0), nil, false},
		{"revoked send before invalidation", snapshotRows().AddRow(1, 456, 100, false, view|send, 0, 0, 0, send), nil, false},
		{"owner", snapshotRows().AddRow(1, 456, 100, true, 0, 0, view|send, 0, 0), nil, true},
		{"administrator", snapshotRows().AddRow(1, 456, 100, false, int64(permissions.ADMINISTRATOR), 0, view|send, 0, 0), nil, true},
		{"DM participant", snapshotRows().AddRow(1, nil, 100, false, 0, 0, 0, 0, 0), nil, true},
		{"DM blocked", snapshotRows(), nil, false},
		{"removed member", snapshotRows(), nil, false},
		{"deleted channel", snapshotRows(), nil, false},
		{"unsupported channel type", snapshotRows(), nil, false},
		{"query failure", nil, errors.New("database unavailable"), false},
		{"row failure after eligible row", snapshotRows().AddRow(1, 456, 100, false, view|send, 0, 0, 0, 0).
			AddRow(1, 456, 100, false, view|send, 0, 0, 0, 0).RowError(1, errors.New("read interrupted")), nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			client := testClient(NewHub(db), 1, []int64{100}, []int64{456})
			client.db = db
			client.lastTyping = make(map[int64]time.Time)
			client.rdb = redis.NewClient(&redis.Options{Addr: "unused"})
			defer client.rdb.Close()
			recorder := &typingPublishRecorder{}
			client.rdb.AddHook(recorder)

			expectActiveSessions(mock, 1)
			expectation := mock.ExpectQuery(regexp.QuoteMeta(typingPermissionRowsQuery)).WithArgs("{1}", int64(100))
			if tc.queryError != nil {
				expectation.WillReturnError(tc.queryError)
			} else {
				expectation.WillReturnRows(tc.rows)
			}
			// Only the authenticated user ID may be sent, even if the client includes another one.
			client.handleMessage([]byte(`{"op":"TYPING_START","d":{"channel_id":"100","user_id":"999"}}`))
			if tc.published {
				if len(recorder.calls) != 1 || recorder.calls[0][1] != "channel:100" {
					t.Fatalf("expected a publish to channel 100, got %v", recorder.calls)
				}
				var event struct {
					Op   string            `json:"op"`
					Type string            `json:"t"`
					Data map[string]string `json:"d"`
				}
				if err := json.Unmarshal([]byte(recorder.calls[0][2].(string)), &event); err != nil {
					t.Fatal(err)
				}
				if event.Op != "DISPATCH" || event.Type != "TYPING_START" || event.Data["user_id"] != "1" || event.Data["channel_id"] != "100" {
					t.Fatalf("unexpected typing event: %+v", event)
				}
			} else if len(recorder.calls) != 0 {
				t.Fatalf("unauthorized typing was published: %v", recorder.calls)
			}
			// A second attempt in the same channel is throttled before PostgreSQL.
			last := client.lastTyping[100]
			client.lastTypingAttempt = time.Now().Add(-typingConnectionInterval)
			client.handleMessage([]byte(`{"op":"TYPING_START","d":{"channel_id":"100"}}`))
			if !client.lastTyping[100].Equal(last) {
				t.Fatal("per-channel throttle allowed another authorization attempt")
			}
			wantCalls := 0
			if tc.published {
				wantCalls = 1
			}
			if len(recorder.calls) != wantCalls {
				t.Fatalf("throttled typing was published: %v", recorder.calls)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTypingStartRejectsInvalidOrUnsubscribedChannel(t *testing.T) {
	// No database or Redis client: rejection must happen before calling either.
	client := testClient(NewHub(nil), 1, []int64{100}, nil)
	client.lastTyping = make(map[int64]time.Time)
	for _, data := range []string{
		`{}`, `null`, `{"channel_id":100}`, `{"channel_id":"0"}`, `{"channel_id":"-1"}`, `{"channel_id":"200"}`,
	} {
		client.handleTypingStart(json.RawMessage(data))
	}
	if len(client.lastTyping) != 0 {
		t.Fatal("unsubscribed or malformed requests allocated rate-limit entries")
	}
	unauthenticated := &Client{}
	unauthenticated.handleTypingStart(json.RawMessage(`{"channel_id":"100"}`))
}

func TestTypingStartThrottlesAcrossChannels(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	client := testClient(NewHub(db), 1, []int64{100, 200}, []int64{456})
	client.db = db
	client.lastTyping = map[int64]time.Time{300: time.Now().Add(-typingChannelInterval)}
	// A denied authorization still uses the connection-wide query allowance.
	expectActiveSessions(mock, 1)
	mock.ExpectQuery(regexp.QuoteMeta(typingPermissionRowsQuery)).WithArgs("{1}", int64(100)).WillReturnRows(snapshotRows())
	client.handleTypingStart(json.RawMessage(`{"channel_id":"100"}`))
	if len(client.lastTyping) != 1 || client.lastTyping[100].IsZero() {
		t.Fatal("expected only the recent channel to be tracked")
	}
	client.handleTypingStart(json.RawMessage(`{"channel_id":"200"}`))
	if _, exists := client.lastTyping[200]; exists {
		t.Fatal("connection-wide throttle allowed a new authorization attempt")
	}
	client.lastTypingAttempt = time.Now().Add(-typingConnectionInterval)
	expectActiveSessions(mock, 1)
	mock.ExpectQuery(regexp.QuoteMeta(typingPermissionRowsQuery)).WithArgs("{1}", int64(200)).WillReturnRows(snapshotRows())
	client.handleTypingStart(json.RawMessage(`{"channel_id":"200"}`))
	if client.lastTyping[200].IsZero() {
		t.Fatal("another channel remained throttled after the connection interval")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTypingStartDropsWhenRouteChangesDuringAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Client)
	}{
		{"closed socket", func(client *Client) { client.close() }},
		{"suspended route", func(client *Client) {
			client.hub.mu.Lock()
			defer client.hub.mu.Unlock()
			client.hub.beginRevalidationLocked(client)
			client.hub.detachLocked(client)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var client *Client
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(func(expected, actual string) error {
				if expected == regexp.QuoteMeta(typingPermissionRowsQuery) {
					tc.change(client)
				}
				return sqlmock.QueryMatcherRegexp.Match(expected, actual)
			})))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			client = testClient(NewHub(db), 1, []int64{100}, nil)
			client.db = db
			client.lastTyping = make(map[int64]time.Time)
			viewAndSend := int64(permissions.VIEW_CHANNEL | permissions.SEND_MESSAGES)
			expectActiveSessions(mock, 1)
			mock.ExpectQuery(regexp.QuoteMeta(typingPermissionRowsQuery)).WithArgs("{1}", int64(100)).
				WillReturnRows(snapshotRows().AddRow(1, 456, 100, false, viewAndSend, 0, 0, 0, 0))
			// Redis is nil deliberately. A concurrent close or suspension must
			// prevent publication even when the database returns permission.
			client.handleTypingStart(json.RawMessage(`{"channel_id":"100"}`))
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRevokedSessionCannotPublishTyping(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	client := testClient(NewHub(db), 1, []int64{100}, nil)
	client.db = db
	client.lastTyping = make(map[int64]time.Time)
	mock.ExpectQuery("SELECT s.id, s.user_id, s.device_id, s.expires_at").WithArgs("{1}").WillReturnRows(activeSessionRows())
	client.handleTypingStart(json.RawMessage(`{"channel_id":"100"}`))
	if client.isOpen() {
		t.Fatal("revoked connection was not closed")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEstablishedConnectionRejectsRepeatedIdentify(t *testing.T) {
	hub := NewHub(nil)
	client := testClient(hub, 1, []int64{100}, nil)
	client.handleMessage([]byte(`{"op":"IDENTIFY","d":{"token":"different-token"}}`))
	if client.isOpen() || hub.canDeliver(client, outboundFrame{channelID: 100}) {
		t.Fatal("repeated identify did not close the existing connection")
	}
}

func TestIdleConnectionExpiresAtSessionDeadline(t *testing.T) {
	hub := NewHub(nil)
	client := testClient(hub, 1, nil, nil)
	session := testSession(1)
	session.ExpiresAt = time.Now().Add(20 * time.Millisecond)
	client.session.Store(&session)
	go client.expireSession(session)
	select {
	case <-client.done:
		if time.Now().Before(session.ExpiresAt) {
			t.Fatal("connection closed before session expiry")
		}
	case <-time.After(time.Second):
		t.Fatal("idle connection stayed open past session expiry")
	}
	if hub.canDeliver(client, outboundFrame{}) {
		t.Fatal("expired session can receive queued events")
	}
}

// This limiter models the shared account allowance: the second connection's
// attempt is rejected without making another authorization query.
type sharedTypingLimiter struct{ userAttempts int }

func (l *sharedTypingLimiter) Allow(_ context.Context, scope, subject string, _ ratelimit.Policy) (ratelimit.Decision, error) {
	if scope == "typing-user" {
		l.userAttempts++
		return ratelimit.Decision{Allowed: l.userAttempts == 1}, nil
	}
	return ratelimit.Decision{Allowed: true}, nil
}
func TestTypingLimitSharedAcrossConnections(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	first := testClient(hub, 1, []int64{100}, nil)
	second := testClient(hub, 1, []int64{100}, nil)
	limiter := &sharedTypingLimiter{}
	for _, c := range []*Client{first, second} {
		c.db = db
		c.limiter = limiter
		c.lastTyping = make(map[int64]time.Time)
	}
	expectActiveSessions(mock, 1)
	mock.ExpectQuery(regexp.QuoteMeta(typingPermissionRowsQuery)).WithArgs("{1}", int64(100)).WillReturnRows(snapshotRows())
	first.handleTypingStart(json.RawMessage(`{"channel_id":"100"}`))
	second.handleTypingStart(json.RawMessage(`{"channel_id":"100"}`))
	if limiter.userAttempts != 2 {
		t.Fatal("second connection missed shared allowance")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConnectionInboundLimit(t *testing.T) {
	c := &Client{done: make(chan struct{})}
	now := time.Now()
	for i := 0; i < inboundBurst; i++ {
		if !c.allowInbound(now) {
			t.Fatalf("burst rejected at %d", i)
		}
	}
	if c.allowInbound(now) {
		t.Fatal("oversized burst admitted")
	}
	select {
	case <-c.done:
	default:
		t.Fatal("flooding connection was not closed")
	}
}
