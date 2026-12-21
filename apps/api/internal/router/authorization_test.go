package router

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
	"github.com/synapse/api/internal/auth"
	"github.com/synapse/api/internal/blocks"
	"github.com/synapse/api/internal/channels"
	"github.com/synapse/api/internal/config"
	"github.com/synapse/api/internal/guilds"
	"github.com/synapse/api/internal/messages"
	"github.com/synapse/api/internal/middleware"
	"github.com/synapse/api/internal/permissions"
	"github.com/synapse/api/internal/roles"
	"github.com/synapse/api/internal/users"
	"github.com/synapse/httpauth"
)

// The application uses a dedicated schema on every pooled connection, including
// any reconnected ones. Test data and migrations cannot resolve public tables.
func authorizationDB(t *testing.T) *sql.DB {
	t.Helper()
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
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal("invalid authorization test database configuration")
	}
	t.Cleanup(func() { admin.Close() })
	schema := fmt.Sprintf("authorization_test_%d", time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop authorization test schema: %v", err)
		}
	})
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	if err != nil {
		t.Fatal("could not open isolated authorization test database")
	}
	t.Cleanup(func() { db.Close() })
	var searchPath string
	if err := db.QueryRowContext(ctx, "SHOW search_path").Scan(&searchPath); err != nil || searchPath != schema {
		t.Fatal("authorization test database did not select the isolated schema")
	}
	files, err := filepath.Glob("../../migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("could not locate API migrations")
	}
	for _, file := range files {
		migration, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(migration), "-- +goose Down")
		if _, err := db.ExecContext(ctx, up); err != nil {
			t.Fatalf("apply %s: %v", filepath.Base(file), err)
		}
	}
	return db
}

func TestPostgresAuthorizationRegression(t *testing.T) {
	db := authorizationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(id, username, email, password_hash) VALUES
		(1,'owner','owner@example.invalid','fixture'),
		(2,'member','member@example.invalid','fixture'),
		(3,'outsider','outsider@example.invalid','fixture');
		INSERT INTO guilds(id,owner_id,name) VALUES(1,1,'fixture guild');
		INSERT INTO guild_members(guild_id,user_id) VALUES(1,1),(1,2);
		INSERT INTO channels(id,guild_id,name,type,position) VALUES
			(10,1,'public',0,0),(11,1,'private',0,1),(12,NULL,'direct',3,0);
		INSERT INTO direct_conversations(id,channel_id,user1_id,user2_id) VALUES(100,12,1,2);
		INSERT INTO messages(id,channel_id,author_id,content) VALUES
			(101,10,1,'public fixture'),(102,11,1,'private fixture'),(103,12,2,'direct fixture');`)
	base := permissions.VIEW_CHANNEL | permissions.SEND_MESSAGES | permissions.READ_MESSAGE_HISTORY | permissions.ADD_REACTIONS | permissions.ATTACH_FILES
	exec(`INSERT INTO roles(id,guild_id,name,position,permissions,is_default) VALUES
		(20,1,'everyone',0,$1,true),(21,1,'private access',1,0,false)`, int64(base))
	exec(`INSERT INTO channel_role_permissions(channel_id,role_id,allow_permissions,deny_permissions) VALUES
		(11,20,0,$1),(11,21,$1,0)`, int64(permissions.VIEW_CHANNEL))

	const owner, member, outsider, secondMemberSession = 1, 2, 3, 4
	for _, fixture := range []struct{ sessionID, userID int }{{owner, 1}, {member, 2}, {outsider, 3}, {secondMemberSession, 2}} {
		token := fmt.Sprintf("authorization-fixture-%d", fixture.sessionID)
		hash := sha256.Sum256([]byte(token))
		exec(`INSERT INTO devices(id,user_id,device_id,device_name,platform) VALUES($1,$2,$3,'fixture','web')`, fixture.sessionID, fixture.userID, token)
		exec(`INSERT INTO sessions(id,user_id,device_id,token_hash,expires_at) VALUES($1,$2,$1,$3,timezone('UTC',now())+interval '1 hour')`, fixture.sessionID, fixture.userID, hex.EncodeToString(hash[:]))
	}

	cfg := &config.Config{SessionCookieName: "session_token", AllowedOrigins: map[string]bool{browserOrigin: true}}
	sessions := auth.NewSessionService(auth.NewPGSessionRepository(db), auth.NewPGUserRepository(db), cfg)
	roleRepo := roles.NewPGRepository(db)
	channelRepo := channels.NewPGRepository(db)
	perms := permissions.NewService(permissions.NewPGRoleRepository(db), permissions.NewPGChannelPermissionRepository(db))
	blocked := blocks.NewService(blocks.NewPGRepository(db))
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if err := r.SetTrustedProxies(nil); err != nil {
		t.Fatal(err)
	}
	r.Use(middleware.CORSMiddleware(cfg.AllowedOrigins))
	SetupRoutes(r, sessions, cfg, allowTestLimiter{},
		auth.NewAuthHandler(nil, sessions, cfg, allowTestLimiter{}),
		users.NewHandler(users.NewService(users.NewPGRepository(db), nil, nil, perms, blocked)),
		guilds.NewHandler(guilds.NewService(guilds.NewPGRepository(db), roleRepo, nil, nil)),
		roles.NewHandler(roles.NewService(roleRepo, nil)),
		channels.NewHandler(channels.NewService(channelRepo, roleRepo, nil, perms, nil)),
		messages.NewHandler(messages.NewService(messages.NewPGRepository(db), channelRepo, perms, nil, blocked, nil, nil, nil)),
		nil, nil, nil, nil, blocks.NewHandler(blocked), nil)

	request := func(sessionID int, method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Origin", browserOrigin)
		req.Header.Set("Content-Type", "application/json")
		if sessionID != 0 {
			req.AddCookie(&http.Cookie{Name: cfg.SessionCookieName, Value: fmt.Sprintf("authorization-fixture-%d", sessionID)})
			req.Header.Set(httpauth.SessionIDHeader, strconv.Itoa(sessionID))
		}
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("session %d %s %s: got %d, want %d (%s)", sessionID, method, path, res.Code, want, res.Body.String())
		}
		if want >= 400 && (strings.Contains(res.Body.String(), "private fixture") || strings.Contains(res.Body.String(), "direct fixture")) {
			t.Fatal("denied response exposed private message content")
		}
		return res
	}
	assertChannels := func(sessionID int, want ...int64) {
		t.Helper()
		res := request(sessionID, "GET", "/guilds/1/channels", "", 200)
		var list []channels.Channel
		if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		if len(list) != len(want) {
			t.Fatalf("session %d: got %d channels, want %d", sessionID, len(list), len(want))
		}
		for i, channel := range list {
			if channel.ID != want[i] {
				t.Fatalf("session %d: unexpected visible channel %d", sessionID, channel.ID)
			}
		}
	}
	assertHistory := func(sessionID int, channelID int, content string) {
		t.Helper()
		res := request(sessionID, "GET", fmt.Sprintf("/channels/%d/messages", channelID), "", 200)
		var history []messages.MessageResponse
		if err := json.Unmarshal(res.Body.Bytes(), &history); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, message := range history {
			if message.ChannelID != int64(channelID) {
				t.Fatalf("session %d received history from another channel %d", sessionID, message.ChannelID)
			}
			found = found || message.Content == content
		}
		if !found {
			t.Fatalf("session %d did not receive authorized channel %d history", sessionID, channelID)
		}
	}
	state := func() [7]int {
		t.Helper()
		var counts [7]int
		if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM messages), (SELECT count(*) FROM message_reactions),
			(SELECT count(*) FROM pending_uploads), (SELECT count(*) FROM member_roles), (SELECT count(*) FROM outbox_events),
			(SELECT count(*) FROM direct_conversations), (SELECT count(*) FROM messages WHERE deleted_at IS NOT NULL OR edited_at IS NOT NULL)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6]); err != nil {
			t.Fatal(err)
		}
		return counts
	}
	assertUnchanged := func(before [7]int) {
		t.Helper()
		if after := state(); after != before {
			t.Fatalf("denied operations changed database counts: before %v after %v", before, after)
		}
	}
	const message = `{"content":"attempted write"}`
	const upload = `{"category":"attachment","file_name":"photo.png","size":10,"content_type":"image/png"}`

	// An authenticated outsider cannot access guild metadata, private content,
	// or the existing DM. A member sees only channels allowed by current roles.
	before := state()
	request(0, "GET", "/guilds/1/channels", "", 401)
	for _, path := range []string{"/guilds/1", "/guilds/1/channels", "/guilds/1/members", "/guilds/1/roles", "/channels/10/messages", "/channels/11/messages", "/channels/12/messages"} {
		request(outsider, "GET", path, "", 403)
	}
	request(outsider, "POST", "/channels/12/messages", message, 403)
	request(outsider, "POST", "/channels/10/messages", message, 403)
	request(member, "PUT", "/guilds/1/members/2/roles/21", "", 403)
	assertChannels(owner, 10, 11)
	assertChannels(member, 10)
	assertHistory(member, 10, "public fixture")
	assertHistory(owner, 11, "private fixture")
	assertHistory(member, 12, "direct fixture")
	request(member, "GET", "/channels/11/messages", "", 403)
	request(member, "POST", "/channels/11/messages", message, 403)
	request(member, "PATCH", "/channels/11/messages/102", message, 403)
	request(member, "DELETE", "/channels/11/messages/102", "", 403)
	request(member, "GET", "/channels/11/attachments/123", "", 403)
	request(member, "POST", "/channels/11/attachments/upload-url", upload, 403)
	request(member, "PUT", "/channels/11/messages/102/reactions/heart", "", 403)
	assertUnchanged(before)

	// The same existing session gains and loses access through role assignment
	// and channel override mutations on the real administrative routes.
	request(owner, "PUT", "/guilds/1/members/2/roles/21", "", 204)
	assertChannels(member, 10, 11)
	assertHistory(member, 11, "private fixture")
	request(owner, "DELETE", "/channels/11/permissions/21", "", 204)
	assertChannels(member, 10)
	request(member, "GET", "/channels/11/messages", "", 403)
	request(owner, "PUT", "/channels/11/permissions/21", fmt.Sprintf(`{"allow_permissions":"%d","deny_permissions":"0"}`, permissions.VIEW_CHANNEL), 204)
	assertHistory(member, 11, "private fixture")
	request(owner, "DELETE", "/guilds/1/members/2/roles/21", "", 204)
	assertChannels(member, 10)
	request(member, "GET", "/channels/11/messages", "", 403)
	request(owner, "PATCH", "/guilds/1/roles/20", fmt.Sprintf(`{"permissions":"%d"}`, base&^permissions.VIEW_CHANNEL), 200)
	assertChannels(member)
	request(member, "GET", "/channels/10/messages", "", 403)
	request(owner, "PATCH", "/guilds/1/roles/20", fmt.Sprintf(`{"permissions":"%d"}`, base), 200)
	assertChannels(member, 10)
	assertHistory(member, 10, "public fixture")

	// Blocking either participant prevents DM creation and new interactions.
	// Existing history remains available to the participants.
	for _, blocker := range []int{owner, member} {
		other := owner
		if blocker == owner {
			other = member
		}
		blockPath := fmt.Sprintf("/users/@me/blocks/%d", other)
		request(blocker, "POST", blockPath, "", 200)
		before := state()
		for _, session := range []int{owner, member} {
			recipient := owner
			if session == owner {
				recipient = member
			}
			request(session, "POST", "/dms", fmt.Sprintf(`{"recipient_id":"%d"}`, recipient), 403)
			request(session, "POST", "/channels/12/messages", message, 403)
			request(session, "PUT", "/channels/12/messages/103/reactions/heart", "", 403)
			request(session, "POST", "/channels/12/attachments/upload-url", upload, 403)
		}
		request(member, "PATCH", "/channels/12/messages/103", message, 403)
		request(member, "PUT", "/channels/10/messages/101/reactions/heart", "", 403)
		assertHistory(member, 12, "direct fixture")
		assertUnchanged(before)
		request(blocker, "DELETE", blockPath, "", 200)
		request(member, "POST", "/channels/12/messages", `{"content":"allowed after unblock"}`, 201)
	}

	// Revoking membership removes guild access even with an active session.
	request(owner, "DELETE", "/guilds/1/members/2", "", 204)
	request(member, "GET", "/guilds/1/channels", "", 403)
	request(member, "GET", "/channels/10/messages", "", 403)
	request(member, "POST", "/channels/10/messages", message, 403)
	assertHistory(member, 12, "direct fixture")

	// A different account cannot revoke this session. The valid revocation
	// invalidates only that session and leaves another device authenticated.
	request(outsider, "DELETE", "/users/@me/sessions/2", "", 404)
	assertHistory(member, 12, "direct fixture")
	request(member, "DELETE", "/users/@me/sessions/2", "", 200)
	before = state()
	request(member, "GET", "/channels/12/messages", "", 401)
	request(member, "POST", "/channels/12/messages", message, 401)
	assertUnchanged(before)
	assertHistory(secondMemberSession, 12, "direct fixture")
	assertHistory(owner, 11, "private fixture")
}
