package websocket

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/synapse/permissions"
)

func TestResolveInitialSubscriptions(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	columns := []string{"guild_id", "channel_id", "is_owner", "base", "everyone_allow", "everyone_deny", "roles_allow", "roles_deny"}
	view := int64(permissions.VIEW_CHANNEL)
	rows := sqlmock.NewRows(columns).
		AddRow(1, 100, false, view, 0, 0, 0, 0).                             // Public channel
		AddRow(1, 101, false, view, 0, view, 0, 0).                          // Default role denies access
		AddRow(1, 102, false, view, 0, 0, 0, view).                          // Assigned role denies access
		AddRow(1, 103, false, view, 0, view, view, 0).                       // Assigned role grants access
		AddRow(1, 104, false, view, 0, 0, view, view).                       // Assigned-role allows win over denies
		AddRow(1, 105, false, 0, 0, 0, 0, 0).                                // No VIEW_CHANNEL permission
		AddRow(1, 106, false, 0, int64(permissions.ADMINISTRATOR), 0, 0, 0). // Channel override cannot grant administrator
		AddRow(2, 200, true, 0, 0, view, 0, view).                           // Guild owner bypass
		AddRow(3, 300, false, int64(permissions.ADMINISTRATOR), 0, view, 0, view).
		AddRow(4, nil, false, 0, 0, 0, 0, 0).  // Guild without channels
		AddRow(nil, 400, false, 0, 0, 0, 0, 0) // Authorized direct message

	mock.ExpectQuery("WITH memberships AS").WithArgs(int64(123)).WillReturnRows(rows)
	channels, guilds, err := ResolveInitialSubscriptions(context.Background(), db, 123)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{100, 103, 104, 200, 300, 400}; !slices.Equal(channels, want) {
		t.Errorf("channels = %v, want %v", channels, want)
	}
	if want := []int64{1, 2, 3, 4}; !slices.Equal(guilds, want) {
		t.Errorf("guilds = %v, want %v", guilds, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveInitialSubscriptions_FailsClosed(t *testing.T) {
	for _, tc := range []string{"query error", "row error", "scan error"} {
		t.Run(tc, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			expectation := mock.ExpectQuery("WITH memberships AS").WithArgs(int64(123))
			if tc == "query error" {
				expectation.WillReturnError(errors.New("database unavailable"))
			} else {
				rows := sqlmock.NewRows([]string{"guild_id", "channel_id", "is_owner", "base", "everyone_allow", "everyone_deny", "roles_allow", "roles_deny"}).
					AddRow(1, 100, false, int64(permissions.VIEW_CHANNEL), 0, 0, 0, 0).
					AddRow(1, 101, false, int64(permissions.VIEW_CHANNEL), 0, 0, 0, 0)
				if tc == "row error" {
					rows.RowError(1, errors.New("database read interrupted"))
				} else {
					rows.AddRow(1, 102, "invalid boolean", 0, 0, 0, 0, 0)
				}
				expectation.WillReturnRows(rows)
			}

			channels, guilds, err := ResolveInitialSubscriptions(context.Background(), db, 123)
			if err == nil || len(channels) != 0 || len(guilds) != 0 {
				t.Fatalf("expected failure without partial subscriptions, got channels=%v guilds=%v err=%v", channels, guilds, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func expectGuildChannel(mock sqlmock.Sqlmock, ownerID int64) {
	mock.ExpectQuery("SELECT guild_id FROM channels").WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"guild_id"}).AddRow(456))
	mock.ExpectQuery("SELECT owner_id FROM guilds").WithArgs(456).
		WillReturnRows(sqlmock.NewRows([]string{"owner_id"}).AddRow(ownerID))
}

func TestResolveChannelAccess_NonMember(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	expectGuildChannel(mock, 999)
	mock.ExpectQuery("SELECT user_id FROM guild_members").WithArgs(456, "{1}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

	perm, err := ResolveChannelAccess(context.Background(), db, 1, 100)
	if err != nil || perm != 0 {
		t.Fatalf("expected no permissions for non-member, got %d, %v", perm, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveChannelAccess_OwnerBypass(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	expectGuildChannel(mock, 1)
	perm, err := ResolveChannelAccess(context.Background(), db, 1, 100)
	if err != nil || perm != permissions.ResolveGuildPermissions(nil, true) {
		t.Fatalf("expected full owner permissions, got %d, %v", perm, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveChannelAccess_AdministratorBypass(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	expectGuildChannel(mock, 999)
	mock.ExpectQuery("SELECT user_id FROM guild_members").WithArgs(456, "{1}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(1))
	mock.ExpectQuery("SELECT id, permissions FROM roles").WithArgs(456).
		WillReturnRows(sqlmock.NewRows([]string{"id", "permissions"}).AddRow(10, int64(0)))
	mock.ExpectQuery("SELECT mr.user_id, r.id, r.permissions").WithArgs(456, "{1}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "role_id", "permissions"}).AddRow(1, 20, int64(permissions.ADMINISTRATOR)))

	perm, err := ResolveChannelAccess(context.Background(), db, 1, 100)
	if err != nil || perm != permissions.ResolveGuildPermissions(nil, true) {
		t.Fatalf("expected full administrator permissions, got %d, %v", perm, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveChannelAccess_DenyAllowOrder(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	expectGuildChannel(mock, 999)
	mock.ExpectQuery("SELECT user_id FROM guild_members").WithArgs(456, "{1}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(1))
	mock.ExpectQuery("SELECT id, permissions FROM roles").WithArgs(456).
		WillReturnRows(sqlmock.NewRows([]string{"id", "permissions"}).AddRow(10, int64(permissions.VIEW_CHANNEL)))
	mock.ExpectQuery("SELECT mr.user_id, r.id, r.permissions").WithArgs(456, "{1}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "role_id", "permissions"}).AddRow(1, 20, int64(0)))
	mock.ExpectQuery("SELECT role_id, allow_permissions, deny_permissions FROM channel_role_permissions").WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"role_id", "allow_permissions", "deny_permissions"}).
			AddRow(10, 0, int64(permissions.VIEW_CHANNEL)).
			AddRow(20, int64(permissions.VIEW_CHANNEL), 0))

	perm, err := ResolveChannelAccess(context.Background(), db, 1, 100)
	if err != nil || !permissions.HasPermission(perm, permissions.VIEW_CHANNEL) {
		t.Fatalf("expected custom role allow to override default deny, got %d, %v", perm, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveChannelAccessBatch_DM(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("SELECT guild_id FROM channels").WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"guild_id"}).AddRow(nil))
	mock.ExpectQuery("SELECT user1_id, user2_id FROM direct_conversations").WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"user1_id", "user2_id"}).AddRow(1, 2))

	result, err := ResolveChannelAccessBatch(context.Background(), db, []int64{1, 2, 3}, 100)
	if err != nil || result[1] != permissions.VIEW_CHANNEL || result[2] != permissions.VIEW_CHANNEL || result[3] != 0 {
		t.Fatalf("expected access for DM participants only, got %v, %v", result, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveChannelAccess_DeletedChannel(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectQuery("SELECT guild_id FROM channels").WithArgs(100).WillReturnError(sql.ErrNoRows)
	perm, err := ResolveChannelAccess(context.Background(), db, 1, 100)
	if err != nil || perm != 0 {
		t.Fatalf("expected deleted channel to deny access, got %d, %v", perm, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveChannelAccess_RoleQueryFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	expectGuildChannel(mock, 999)
	mock.ExpectQuery("SELECT user_id FROM guild_members").WithArgs(456, "{1}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(1))
	mock.ExpectQuery("SELECT id, permissions FROM roles").WithArgs(456).
		WillReturnRows(sqlmock.NewRows([]string{"id", "permissions"}).AddRow(10, int64(permissions.VIEW_CHANNEL)))
	mock.ExpectQuery("SELECT mr.user_id, r.id, r.permissions").WithArgs(456, "{1}").
		WillReturnError(errors.New("role query failed"))

	perm, err := ResolveChannelAccess(context.Background(), db, 1, 100)
	if err == nil || perm != 0 {
		t.Fatalf("expected no permissions on role query failure, got %d, %v", perm, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveChannelAccessBatch(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock db: %s", err)
	}
	defer db.Close()

	// 1. Guild ID
	mock.ExpectQuery("SELECT guild_id FROM channels").
		WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"guild_id"}).AddRow(456))

	// Owner lookup
	mock.ExpectQuery("SELECT owner_id FROM guilds").
		WithArgs(456).
		WillReturnRows(sqlmock.NewRows([]string{"owner_id"}).AddRow(999))

	// 2. Members check for users [1, 2]
	mock.ExpectQuery("SELECT user_id FROM guild_members").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(1).AddRow(2))

	// 3. Default role
	mock.ExpectQuery("SELECT id, permissions FROM roles").
		WithArgs(456).
		WillReturnRows(sqlmock.NewRows([]string{"id", "permissions"}).AddRow(10, int64(permissions.VIEW_CHANNEL)))

	// 4. Custom role permissions
	mock.ExpectQuery("SELECT mr.user_id, r.id, r.permissions").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "role_id", "permissions"}).
			AddRow(1, 20, int64(0)).
			AddRow(2, 30, int64(0)))

	// 5. Channel overrides
	mock.ExpectQuery("SELECT role_id, allow_permissions, deny_permissions FROM channel_role_permissions").
		WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"role_id", "allow_permissions", "deny_permissions"}).
			AddRow(10, 0, 0).
			AddRow(20, 0, int64(permissions.VIEW_CHANNEL))) // User 1 custom role denies VIEW_CHANNEL

	res, err := ResolveChannelAccessBatch(context.Background(), db, []int64{1, 2}, 100)
	if err != nil {
		t.Fatalf("Unexpected error: %s", err)
	}

	if permissions.HasPermission(res[1], permissions.VIEW_CHANNEL) {
		t.Errorf("User 1 should be denied VIEW_CHANNEL, got perms %d", res[1])
	}
	if !permissions.HasPermission(res[2], permissions.VIEW_CHANNEL) {
		t.Errorf("User 2 should retain VIEW_CHANNEL, got perms %d", res[2])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestHub_HandleChannelPermissionsUpdate_GainingLosing(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock db: %s", err)
	}
	defer db.Close()

	hub := NewHub(db)

	c1 := &Client{
		hub:        hub,
		userID:     1,
		channelIDs: []int64{100},
		send:       make(chan []byte, 10),
	}
	c2 := &Client{
		hub:        hub,
		userID:     2,
		channelIDs: []int64{},
		send:       make(chan []byte, 10),
	}

	hub.clients[c1] = true
	hub.clients[c2] = true

	hub.guildClients[456] = map[*Client]bool{c1: true, c2: true}
	hub.channelClients[100] = map[*Client]bool{c1: true}

	// 1. Mock queries for ResolveChannelAccessBatch
	// Guild ID
	mock.ExpectQuery("SELECT guild_id FROM channels").
		WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"guild_id"}).AddRow(456))

	// Owner lookup
	mock.ExpectQuery("SELECT owner_id FROM guilds").
		WithArgs(456).
		WillReturnRows(sqlmock.NewRows([]string{"owner_id"}).AddRow(999))

	// Members check for users [1, 2]
	mock.ExpectQuery("SELECT user_id FROM guild_members").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(1).AddRow(2))

	// Default role
	mock.ExpectQuery("SELECT id, permissions FROM roles").
		WithArgs(456).
		WillReturnRows(sqlmock.NewRows([]string{"id", "permissions"}).AddRow(10, int64(permissions.VIEW_CHANNEL)))

	// Custom role permissions (user 1 has custom role 20; user 2 has custom role 30)
	mock.ExpectQuery("SELECT mr.user_id, r.id, r.permissions").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "role_id", "permissions"}).
			AddRow(1, 20, int64(0)).
			AddRow(2, 30, int64(0)))

	// Overrides lookup
	// Default role allows VIEW_CHANNEL. Custom role 20 denies VIEW_CHANNEL.
	mock.ExpectQuery("SELECT role_id, allow_permissions, deny_permissions FROM channel_role_permissions").
		WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"role_id", "allow_permissions", "deny_permissions"}).
			AddRow(10, 0, 0).
			AddRow(20, 0, int64(permissions.VIEW_CHANNEL)))

	hub.HandleChannelPermissionsUpdate(context.Background(), 456, 100, true)

	// User 1 should have lost access (unsubscribed)
	hub.mu.RLock()
	if hub.channelClients[100][c1] {
		t.Error("Expected c1 to be unsubscribed from channel 100")
	}
	// User 2 should have gained access (subscribed)
	if !hub.channelClients[100][c2] {
		t.Error("Expected c2 to be subscribed to channel 100")
	}
	hub.mu.RUnlock()

	// Assert c1 received CHANNEL_DELETE dispatch notice
	select {
	case msg := <-c1.send:
		if len(msg) == 0 {
			t.Error("Expected lost access dispatch notice")
		}
	default:
		t.Error("No notice was sent to c1")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestHub_HandleGuildRoleUpdate_GrantsAdminFastPath(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock db: %s", err)
	}
	defer db.Close()

	hub := NewHub(db)

	c1 := &Client{
		hub:        hub,
		userID:     1,
		channelIDs: []int64{},
		send:       make(chan []byte, 10),
	}
	hub.clients[c1] = true
	hub.guildClients[456] = map[*Client]bool{c1: true}

	// 1. Mock query for role holders
	mock.ExpectQuery("SELECT user_id FROM member_roles").
		WithArgs(456, 20).
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(1))

	// 2. Mock restricted channels
	mock.ExpectQuery("SELECT DISTINCT channel_id FROM channel_role_permissions").
		WithArgs(456).
		WillReturnRows(sqlmock.NewRows([]string{"channel_id"}).AddRow(100))

	// Call HandleGuildRoleUpdate with grantsAdmin = true
	// We expect NO per-channel ResolveChannelAccessBatch query! (If it attempts to run it, sqlmock will fail with "unexpected query").
	hub.HandleGuildRoleUpdate(context.Background(), 456, 20, true)

	hub.mu.RLock()
	if !hub.channelClients[100][c1] {
		t.Error("Expected c1 to be subscribed directly to channel 100 via ADMINISTRATOR fast path")
	}
	hub.mu.RUnlock()
}
