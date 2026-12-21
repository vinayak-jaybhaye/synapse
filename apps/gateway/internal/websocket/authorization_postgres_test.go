package websocket

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"
	gtwauth "github.com/synapse/gateway/internal/auth"
	"github.com/synapse/permissions"
)

func TestPostgresGatewayAuthorizationRegression(t *testing.T) {
	dsn := os.Getenv("TEST_AUTHORIZATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_AUTHORIZATION_POSTGRES_DSN is not set")
	}
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		var err error
		dsn, err = pq.ParseURL(dsn)
		if err != nil {
			t.Fatal("invalid authorization test database URL")
		}
	}
	// Keep the gateway query fixtures in a private temporary schema on one
	// connection. Even a reconnected session cannot fall back to public tables.
	db, err := sql.Open("postgres", dsn+" search_path=pg_temp")
	if err != nil {
		t.Fatal("invalid authorization test database configuration")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var searchPath string
	if err := db.QueryRowContext(ctx, "SHOW search_path").Scan(&searchPath); err != nil || searchPath != "pg_temp" {
		t.Fatal("gateway test database did not select the temporary schema")
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TEMP TABLE guilds(id bigint, owner_id bigint, deleted_at timestamptz);
		CREATE TEMP TABLE guild_members(guild_id bigint,user_id bigint);
		CREATE TEMP TABLE roles(id bigint,guild_id bigint,permissions bigint,is_default boolean);
		CREATE TEMP TABLE member_roles(guild_id bigint,user_id bigint,role_id bigint);
		CREATE TEMP TABLE channels(id bigint,guild_id bigint,deleted_at timestamptz);
		CREATE TEMP TABLE channel_role_permissions(channel_id bigint,role_id bigint,allow_permissions bigint,deny_permissions bigint);
		CREATE TEMP TABLE direct_conversations(channel_id bigint,user1_id bigint,user2_id bigint);
		CREATE TEMP TABLE devices(id bigint,user_id bigint,status text);
		CREATE TEMP TABLE sessions(id bigint,user_id bigint,device_id bigint,expires_at timestamp,revoked_at timestamp);
		INSERT INTO guilds VALUES(1,1,NULL);
		INSERT INTO guild_members VALUES(1,1),(1,2);
		INSERT INTO channels VALUES(10,1,NULL),(11,1,NULL),(12,NULL,NULL);
		INSERT INTO direct_conversations VALUES(12,1,2);
		INSERT INTO devices VALUES(1,1,'ACTIVE'),(2,2,'ACTIVE'),(3,3,'ACTIVE'),(4,2,'ACTIVE');
		INSERT INTO sessions SELECT id,user_id,id,timezone('UTC',now())+interval '1 hour',NULL FROM devices;`)
	view := int64(permissions.VIEW_CHANNEL)
	exec(`INSERT INTO roles VALUES(20,1,$1,true),(21,1,0,false)`, view)
	exec(`INSERT INTO channel_role_permissions VALUES(11,20,0,$1),(11,21,$1,0)`, view)

	hub := NewHub(db)
	receive := func(client *Client) outboundFrame {
		t.Helper()
		select {
		case frame := <-client.send:
			return frame
		default:
			t.Fatal("expected outbound gateway frame")
			return outboundFrame{}
		}
	}
	formatIDs := func(ids []int64) []string {
		result := make([]string, len(ids))
		for i, id := range ids {
			result[i] = strconv.FormatInt(id, 10)
		}
		return result
	}
	register := func(sessionID, userID int64, channels, guilds []string) *Client {
		t.Helper()
		client := &Client{hub: hub, limiter: allowTestLimiter{}, send: make(chan outboundFrame, 16), done: make(chan struct{})}
		session := testSession(sessionID)
		session.UserID = userID
		if err := hub.register(ctx, client, session); err != nil {
			t.Fatal(err)
		}
		var ready struct {
			Type string `json:"t"`
			Data struct {
				UserID   int64   `json:"user_id"`
				Channels []int64 `json:"channels"`
				Guilds   []int64 `json:"guilds"`
			} `json:"d"`
		}
		if err := json.Unmarshal(receive(client).payload, &ready); err != nil {
			t.Fatal(err)
		}
		if ready.Type != "READY" || ready.Data.UserID != userID || !slices.Equal(formatIDs(ready.Data.Channels), channels) || !slices.Equal(formatIDs(ready.Data.Guilds), guilds) {
			t.Fatalf("session %d received incorrect initial authorization", sessionID)
		}
		assertSnapshot(t, client, channels, guilds)
		t.Cleanup(func() { hub.unregister(client) })
		return client
	}
	owner := register(1, 1, []string{"10", "11", "12"}, []string{"1"})
	member := register(2, 2, []string{"10", "12"}, []string{"1"})
	second := register(4, 2, []string{"10", "12"}, []string{"1"})
	outsider := register(3, 3, nil, nil)
	for _, channel := range []int64{10, 11, 12} {
		if hub.hasChannelSubscription(outsider, channel) {
			t.Fatal("outsider received a channel subscription")
		}
	}

	exec(`INSERT INTO pg_temp.member_roles VALUES(1,2,21)`)
	hub.ReconcileGuild(ctx, 1)
	assertSnapshot(t, owner, []string{"10", "11", "12"}, []string{"1"})
	for _, client := range []*Client{member, second} {
		assertSnapshot(t, client, []string{"10", "11", "12"}, []string{"1"})
	}
	hub.BroadcastToChannel(ctx, 11, []byte("authorized private event"))
	for _, client := range []*Client{owner, member, second} {
		if len(client.send) != 1 {
			t.Fatal("authorized private event was not queued")
		}
	}
	if len(outsider.send) != 0 {
		t.Fatal("private event reached outsider")
	}
	exec(`DELETE FROM pg_temp.member_roles WHERE user_id=2`)
	// Fan-out may encounter stale routes before the invalidation event arrives.
	// It must check authorization and repair those routes before delivering.
	hub.BroadcastToChannel(ctx, 11, []byte("event after role revocation"))
	for _, client := range []*Client{member, second} {
		queued := receive(client)
		if string(queued.payload) != "authorized private event" || hub.canDeliver(client, queued) || hub.hasChannelSubscription(client, 11) {
			t.Fatal("role revocation retained access to a queued private event")
		}
		assertSnapshot(t, client, []string{"10", "12"}, []string{"1"})
		if len(client.send) != 0 {
			t.Fatal("revoked client received another private frame")
		}
	}
	for _, payload := range []string{"authorized private event", "event after role revocation"} {
		frame := receive(owner)
		if string(frame.payload) != payload || !hub.canDeliver(owner, frame) {
			t.Fatal("unaffected owner lost access to an authorized private event")
		}
	}

	exec(`DELETE FROM pg_temp.guild_members WHERE user_id=2`)
	hub.ReconcileGuild(ctx, 1)
	assertSnapshot(t, owner, []string{"10", "11", "12"}, []string{"1"})
	for _, client := range []*Client{member, second} {
		assertSnapshot(t, client, []string{"12"}, nil)
	}
	exec(`UPDATE pg_temp.sessions SET revoked_at=timezone('UTC',now()) WHERE id=2`)
	hub.ReconcileSessions(ctx, 2)
	if member.isOpen() || !second.isOpen() || !owner.isOpen() {
		t.Fatal("session revocation did not affect exactly the revoked session")
	}
	connection := &Client{hub: hub, send: make(chan outboundFrame, 16), done: make(chan struct{})}
	if err := hub.register(ctx, connection, testSession(2)); !errors.Is(err, gtwauth.ErrInvalidSession) {
		t.Fatalf("revoked session was able to reconnect: %v", err)
	}
	hub.BroadcastToChannel(ctx, 12, []byte("direct event"))
	if len(member.send) != 0 || len(outsider.send) != 0 || len(second.send) != 1 || len(owner.send) != 1 {
		t.Fatal("DM event reached revoked or unauthorized connections or missed authorized ones")
	}
}
