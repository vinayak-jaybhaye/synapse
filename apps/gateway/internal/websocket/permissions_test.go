package websocket

import (
	"context"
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

	columns := []string{"user_id", "guild_id", "channel_id", "is_owner", "base", "everyone_allow", "everyone_deny", "roles_allow", "roles_deny"}
	view := int64(permissions.VIEW_CHANNEL)
	rows := sqlmock.NewRows(columns).
		AddRow(123, 1, 100, false, view, 0, 0, 0, 0).                             // Public channel
		AddRow(123, 1, 101, false, view, 0, view, 0, 0).                          // Default role denies access
		AddRow(123, 1, 102, false, view, 0, 0, 0, view).                          // Assigned role denies access
		AddRow(123, 1, 103, false, view, 0, view, view, 0).                       // Assigned role grants access
		AddRow(123, 1, 104, false, view, 0, 0, view, view).                       // Assigned-role allows win over denies
		AddRow(123, 1, 105, false, 0, 0, 0, 0, 0).                                // No VIEW_CHANNEL permission
		AddRow(123, 1, 106, false, 0, int64(permissions.ADMINISTRATOR), 0, 0, 0). // Channel override cannot grant administrator
		AddRow(123, 2, 200, true, 0, 0, view, 0, view).                           // Guild owner bypass
		AddRow(123, 3, 300, false, int64(permissions.ADMINISTRATOR), 0, view, 0, view).
		AddRow(123, 4, nil, false, 0, 0, 0, 0, 0).  // Guild without channels
		AddRow(123, nil, 400, false, 0, 0, 0, 0, 0) // Authorized direct message

	mock.ExpectQuery("WITH memberships AS").WithArgs("{123}", int64(0)).WillReturnRows(rows)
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

			expectation := mock.ExpectQuery("WITH memberships AS").WithArgs("{123}", int64(0))
			if tc == "query error" {
				expectation.WillReturnError(errors.New("database unavailable"))
			} else {
				rows := sqlmock.NewRows([]string{"user_id", "guild_id", "channel_id", "is_owner", "base", "everyone_allow", "everyone_deny", "roles_allow", "roles_deny"}).
					AddRow(123, 1, 100, false, int64(permissions.VIEW_CHANNEL), 0, 0, 0, 0).
					AddRow(123, 1, 101, false, int64(permissions.VIEW_CHANNEL), 0, 0, 0, 0)
				if tc == "row error" {
					rows.RowError(1, errors.New("database read interrupted"))
				} else {
					rows.AddRow(123, 1, 102, "invalid boolean", 0, 0, 0, 0, 0)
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

func TestResolveChannelAccessBatch(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	view := int64(permissions.VIEW_CHANNEL)
	admin := int64(permissions.ADMINISTRATOR)
	full := permissions.ResolveGuildPermissions(nil, true)
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1,2,3,4,5,6}", int64(100)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, view, 0, 0, 0, view).     // Assigned role denies view
		AddRow(2, 456, 100, false, view, 0, view, view, 0).  // Assigned role allows over default deny
		AddRow(3, 456, 100, true, 0, 0, view, 0, view).      // Owner
		AddRow(4, 456, 100, false, admin, 0, view, 0, view). // Administrator
		AddRow(5, 456, 100, false, 0, admin, 0, 0, 0))       // Override cannot grant administrator
	result, err := ResolveChannelAccessBatch(context.Background(), db, []int64{1, 2, 3, 4, 5, 6}, 100)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]permissions.Permission{1: 0, 2: permissions.VIEW_CHANNEL, 3: full, 4: full, 5: 0, 6: 0}
	for userID, mask := range want {
		if result[userID] != mask {
			t.Errorf("user %d: permissions %d, want %d", userID, result[userID], mask)
		}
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
	channelID := int64(123456789012345678)
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1,2,3}", channelID).WillReturnRows(snapshotRows().
		AddRow(1, nil, channelID, false, 0, 0, 0, 0, 0).
		AddRow(2, nil, channelID, false, 0, 0, 0, 0, 0))
	result, err := ResolveChannelAccessBatch(context.Background(), db, []int64{1, 2, 3}, channelID)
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
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(100)).WillReturnRows(snapshotRows())
	perm, err := ResolveChannelAccess(context.Background(), db, 1, 100)
	if err != nil || perm != 0 {
		t.Fatalf("expected deleted channel to deny access, got %d, %v", perm, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveChannelAccessBatch_FailsClosed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1,2}", int64(100)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, int64(permissions.VIEW_CHANNEL), 0, 0, 0, 0).
		AddRow(2, 456, 100, true, 0, 0, 0, 0, 0).
		RowError(1, errors.New("database read failed")))
	result, err := ResolveChannelAccessBatch(context.Background(), db, []int64{1, 2}, 100)
	if err == nil || len(result) != 0 {
		t.Fatalf("expected failure without partial results, got %v, %v", result, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
