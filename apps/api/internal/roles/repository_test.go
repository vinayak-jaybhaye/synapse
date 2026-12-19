package roles

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/synapse/api/internal/events"
)

type eventPayloadMatcher map[string]string

func (m eventPayloadMatcher) Match(value driver.Value) bool {
	var payload map[string]any
	data, ok := value.([]byte)
	if !ok || json.Unmarshal(data, &payload) != nil {
		return false
	}
	for key, expected := range m {
		if payload[key] != expected {
			return false
		}
	}
	return true
}

func TestRoleMutationsCommitOutbox(t *testing.T) {
	role := &Role{ID: 22, GuildID: 10, Permissions: 1024, Name: "Member"}
	for _, tc := range []struct {
		name, query, event string
		payload            eventPayloadMatcher
		mutate             func(Repository) error
	}{
		{"create", "INSERT INTO roles", events.GuildRoleCreate, eventPayloadMatcher{"id": "22", "guild_id": "10"}, func(repo Repository) error { return repo.Create(context.Background(), role) }},
		{"update", "UPDATE roles", events.GuildRoleUpdate, eventPayloadMatcher{"id": "22", "guild_id": "10", "permissions": "1024"}, func(repo Repository) error { return repo.Update(context.Background(), role) }},
		{"delete", "DELETE FROM roles", events.GuildRoleDelete, eventPayloadMatcher{"id": "22", "guild_id": "10"}, func(repo Repository) error { return repo.Delete(context.Background(), 10, 22) }},
		{"assign", "INSERT INTO member_roles", events.GuildMemberUpdate, eventPayloadMatcher{"user_id": "11", "guild_id": "10"}, func(repo Repository) error { return repo.AddMemberRole(context.Background(), 10, 11, 22) }},
		{"unassign", "DELETE FROM member_roles", events.GuildMemberUpdate, eventPayloadMatcher{"user_id": "11", "guild_id": "10"}, func(repo Repository) error { return repo.RemoveMemberRole(context.Background(), 10, 11, 22) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectBegin()
			mock.ExpectExec(tc.query).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec("INSERT INTO outbox_events").WithArgs(sqlmock.AnyArg(), int64(10), tc.event, tc.payload, int16(10)).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
			if err := tc.mutate(NewPGRepository(db)); err != nil {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRoleOutboxFailureRollsBackAndNoopSkipsEvent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changed int64
		fail    bool
	}{{"outbox failure", 1, true}, {"no-op assignment", 0, false}} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectBegin()
			mock.ExpectExec("INSERT INTO member_roles").WillReturnResult(sqlmock.NewResult(0, tc.changed))
			if tc.fail {
				mock.ExpectExec("INSERT INTO outbox_events").WillReturnError(errors.New("outbox unavailable"))
				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}
			err = NewPGRepository(db).AddMemberRole(context.Background(), 10, 11, 22)
			if (err != nil) != tc.fail {
				t.Fatalf("unexpected error: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
