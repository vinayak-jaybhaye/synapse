package websocket

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	ws "github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

// Exercise the real HTTP upgrade and WebSocket framing over an in-memory
// connection so protocol tests also work in network-restricted environments.
type wireListener struct {
	conn      net.Conn
	done      chan struct{}
	closeOnce sync.Once
}

func (l *wireListener) Accept() (net.Conn, error) {
	if l.conn != nil {
		conn := l.conn
		l.conn = nil
		return conn, nil
	}
	<-l.done
	return nil, net.ErrClosed
}

func (l *wireListener) Close() error {
	l.closeOnce.Do(func() { close(l.done) })
	return nil
}

func (l *wireListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}
}

type wirePresenceHook struct{}

func (wirePresenceHook) DialHook(next redis.DialHook) redis.DialHook { return next }
func (wirePresenceHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (wirePresenceHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() == "evalsha" || cmd.Name() == "eval" {
			// Keep the test connection from being the first or last online
			// connection, avoiding unrelated presence broadcasts.
			cmd.(*redis.Cmd).SetVal(int64(1))
			return nil
		}
		return next(ctx, cmd)
	}
}

func TestWebSocketBrowserAuthentication(t *testing.T) {
	const trustedOrigin = "http://localhost:3000"
	const cookieToken = "fixture-cookie"
	hash := sha256.Sum256([]byte(cookieToken))
	for _, tc := range []struct {
		name, origin, cookie, query, identify string
		authenticate                          bool
		valid                                 bool
		closeCode                             int
		denied                                bool
	}{
		{"untrusted origin", "https://evil.example", cookieToken, "", "", false, false, 0, true},
		{"null origin", "null", cookieToken, "", "", false, false, 0, true},
		{"browser cookie", trustedOrigin, cookieToken, "", `{"session_id":"1"}`, true, true, 0, false},
		{"browser stale ID", trustedOrigin, cookieToken, "", `{"session_id":"2"}`, true, false, closeInvalidSession, false},
		{"browser bearer forbidden", trustedOrigin, cookieToken, "", `{"token":"fixture-cookie","session_id":"1"}`, false, false, ws.ClosePolicyViolation, false},
		{"browser missing session ID", trustedOrigin, cookieToken, "", `{}`, false, false, ws.ClosePolicyViolation, false},
		{"query is not a credential", trustedOrigin, "", "?token=fixture-cookie", `{"session_id":"1"}`, false, false, closeInvalidSession, false},
		{"originless cookie forbidden", "", cookieToken, "", `{"session_id":"1"}`, false, false, closeInvalidSession, false},
		{"native bearer", "", "", "", `{"token":"fixture-cookie"}`, true, true, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			hub := NewHub(db)
			rdb := redis.NewClient(&redis.Options{Addr: "unused"})
			defer rdb.Close()
			rdb.AddHook(wirePresenceHook{})
			if tc.authenticate {
				session := testSession(1)
				mock.ExpectQuery("SELECT s.id, s.user_id, s.device_id, s.expires_at, s.revoked_at, d.status").
					WithArgs(hex.EncodeToString(hash[:])).WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "device_id", "expires_at", "revoked_at", "status"}).AddRow(1, 1, 1, session.ExpiresAt, nil, "ACTIVE"))
				mock.ExpectExec("UPDATE sessions").WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("UPDATE devices").WillReturnResult(sqlmock.NewResult(0, 1))
				if tc.valid {
					mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows())
					expectActiveSessions(mock, 1)
				}
			}
			serverConn, clientConn := net.Pipe()
			defer clientConn.Close()
			listener := &wireListener{conn: serverConn, done: make(chan struct{})}
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ServeWS(hub, db, rdb, allowTestLimiter{}, "session", map[string]bool{trustedOrigin: true}, nil, w, r)
			})}
			go server.Serve(listener)
			defer server.Close()
			dialer := ws.Dialer{
				HandshakeTimeout: time.Second,
				NetDialContext: func(context.Context, string, string) (net.Conn, error) {
					return clientConn, nil
				},
			}
			headers := http.Header{}
			if tc.origin != "" {
				headers.Set("Origin", tc.origin)
			}
			if tc.cookie != "" {
				headers.Set("Cookie", "session="+tc.cookie)
			}
			conn, res, err := dialer.Dial("ws://test.invalid/ws"+tc.query, headers)
			if tc.denied {
				if err == nil {
					conn.Close()
					t.Fatal("untrusted websocket upgraded")
				}
				if res == nil || res.StatusCode != http.StatusForbidden {
					t.Fatalf("expected origin rejection, got %v", err)
				}
				defer res.Body.Close()
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			if _, _, err := conn.ReadMessage(); err != nil {
				t.Fatal(err)
			}
			if err := conn.WriteJSON(map[string]any{"op": "IDENTIFY", "d": json.RawMessage(tc.identify)}); err != nil {
				t.Fatal(err)
			}
			_, raw, err := conn.ReadMessage()
			if tc.valid {
				if err != nil || !strings.Contains(string(raw), `"t":"READY"`) {
					t.Fatalf("expected READY, got %v", err)
				}
			} else if !ws.IsCloseError(err, tc.closeCode) {
				t.Fatalf("expected close %d, got %v", tc.closeCode, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
