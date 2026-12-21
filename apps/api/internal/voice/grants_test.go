package voice

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestPostgresJoinGrantLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_AUTHORIZATION_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_AUTHORIZATION_POSTGRES_DSN is not set")
	}
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		var err error
		dsn, err = pq.ParseURL(dsn)
		if err != nil {
			t.Fatal("invalid test database URL")
		}
	}
	db, err := sql.Open("postgres", dsn+" search_path=pg_temp")
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var searchPath string
	if err := db.QueryRowContext(ctx, "SHOW search_path").Scan(&searchPath); err != nil || searchPath != "pg_temp" {
		t.Fatal("test database must use temporary schema")
	}
	migration, err := os.ReadFile("../../migrations/010_voice_join_grants.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(migration), "-- +goose Down")
	if _, err := db.ExecContext(ctx, strings.Replace(up, "CREATE TABLE ", "CREATE TEMP TABLE ", 1)); err != nil {
		t.Fatal(err)
	}
	// Also exercise upgrading a database that already applied migration 010.
	revocationMigration, err := os.ReadFile("../../migrations/011_voice_grant_revocation.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ = strings.Cut(string(revocationMigration), "-- +goose Down")
	if _, err := db.ExecContext(ctx, up); err != nil {
		t.Fatal(err)
	}
	store := NewPGGrantStore(db)
	original, err := store.Remember(ctx, Grant{GuildID: 1, ChannelID: 10, UserID: 2, CanSpeak: true})
	if err != nil {
		t.Fatal(err)
	}
	next, err := store.Remember(ctx, Grant{GuildID: 1, ChannelID: 10, UserID: 2})
	if err != nil || next.Generation != original.Generation || !next.CanSpeak {
		t.Fatal("prior broader token was lost during issuance")
	}
	if err := store.MarkRevoked(ctx, original); err != nil {
		t.Fatal(err)
	}
	if grant, err := store.Get(ctx, 1, 10, 2); err != nil || grant == nil || !grant.Revoked {
		t.Fatal("pending revocation was not persisted")
	}
	if _, err := store.Remember(ctx, Grant{GuildID: 1, ChannelID: 10, UserID: 2}); !errors.Is(err, errGrantRevoking) {
		t.Fatalf("pending revocation allowed issuance: %v", err)
	}
	if err := store.Forget(ctx, original); err != nil {
		t.Fatal(err)
	}
	next, err = store.Remember(ctx, Grant{GuildID: 1, ChannelID: 10, UserID: 2})
	if err != nil || next.Generation == original.Generation || next.CanSpeak {
		t.Fatal("revoked generation was reactivated")
	}
	if err := store.Forget(ctx, original); err != nil {
		t.Fatal(err)
	}
	found, err := store.Get(ctx, 1, 10, 2)
	if err != nil || found == nil || found.Generation != next.Generation {
		t.Fatal("stale cleanup removed current credentials")
	}
	if _, err := store.Remember(ctx, Grant{GuildID: 2, ChannelID: 20, UserID: 2}); err != nil {
		t.Fatal(err)
	}
	list, err := store.List(ctx, 1)
	if err != nil || len(list) != 1 || list[0].Generation != next.Generation {
		t.Fatal("guild scoped lookup returned unrelated grants")
	}
	if _, err := db.ExecContext(ctx, "UPDATE pg_temp.voice_join_grants SET expires_at=NOW()-interval '1 second' WHERE guild_id=1"); err != nil {
		t.Fatal(err)
	}
	if found, err := store.Get(ctx, 1, 10, 2); err != nil || found != nil {
		t.Fatal("expired generation was accepted")
	}
	if err := store.Expire(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pg_temp.voice_join_grants").Scan(&count); err != nil || count != 1 {
		t.Fatal("expired credential pruning failed")
	}
}
