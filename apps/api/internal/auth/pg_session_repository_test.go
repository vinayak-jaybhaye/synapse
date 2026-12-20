package auth

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/synapse/api/internal/events"
)

func TestRevocationsPersistGatewayInvalidationAtomically(t *testing.T) {
	for _, operation := range []struct {
		name           string
		revoke         func(SessionRepository) error
		expectMutation func(sqlmock.Sqlmock)
	}{
		{"session", func(repo SessionRepository) error {
			return repo.RevokeSession(context.Background(), 10, 20)
		}, func(mock sqlmock.Sqlmock) {
			mock.ExpectExec("UPDATE sessions").WithArgs(int64(20), int64(10)).WillReturnResult(sqlmock.NewResult(0, 1))
		}},
		{"device", func(repo SessionRepository) error {
			return repo.RevokeDevice(context.Background(), 10, 30)
		}, func(mock sqlmock.Sqlmock) {
			mock.ExpectExec("UPDATE devices").WithArgs(int64(30), int64(10)).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec("UPDATE sessions").WithArgs(int64(30), int64(10)).WillReturnResult(sqlmock.NewResult(0, 2))
		}},
		{"all sessions", func(repo SessionRepository) error {
			return repo.RevokeAllSessions(context.Background(), 10)
		}, func(mock sqlmock.Sqlmock) {
			mock.ExpectExec("UPDATE sessions").WithArgs(int64(10)).WillReturnResult(sqlmock.NewResult(0, 2))
		}},
	} {
		for _, fail := range []bool{false, true} {
			name := operation.name
			if fail {
				name += " outbox failure"
			}
			t.Run(name, func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				mock.ExpectBegin()
				operation.expectMutation(mock)
				event := mock.ExpectExec("INSERT INTO outbox_events").WithArgs(
					sqlmock.AnyArg(), int64(10), events.UserSessionsInvalidated, []byte(`{"user_id":"10"}`), int16(10))
				if fail {
					event.WillReturnError(errors.New("outbox unavailable"))
					mock.ExpectRollback()
				} else {
					event.WillReturnResult(sqlmock.NewResult(0, 1))
					mock.ExpectCommit()
				}
				err = operation.revoke(NewPGSessionRepository(db))
				if (err != nil) != fail {
					t.Fatalf("unexpected revoke result: %v", err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestCreateSessionStoresUTCExpiration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	expires := time.Date(2026, 12, 20, 12, 0, 0, 0, time.FixedZone("IST", 5*60*60+30*60))
	session := &Session{DeviceID: 30, TokenHash: "fixture", ExpiresAt: expires}
	mock.ExpectQuery("INSERT INTO sessions").WithArgs(sqlmock.AnyArg(), int64(30), "fixture", nil, sqlmock.AnyArg(), sqlmock.AnyArg(), expires.UTC()).
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(10))
	if err := NewPGSessionRepository(db).CreateSession(context.Background(), session, ""); err != nil {
		t.Fatal(err)
	}
	if session.ExpiresAt.Location() != time.UTC || !session.ExpiresAt.Equal(expires) {
		t.Fatalf("unexpected expiration: %v", session.ExpiresAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateSessionWithReplacementIsAtomic(t *testing.T) {
	for _, tc := range []struct {
		name      string
		insertErr error
		revokeErr error
		outboxErr error
	}{
		{"replace active cookie", nil, nil, nil},
		{"already revoked or missing cookie", nil, sql.ErrNoRows, nil},
		{"new session insertion failed", errors.New("insert failed"), nil, nil},
		{"old session revocation failed", nil, errors.New("revoke failed"), nil},
		{"gateway invalidation failed", nil, nil, errors.New("outbox failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			session := &Session{DeviceID: 30, TokenHash: "new-token-hash", ExpiresAt: time.Now().Add(time.Hour)}
			mock.ExpectBegin()
			insert := mock.ExpectQuery("INSERT INTO sessions").WithArgs(sqlmock.AnyArg(), int64(30), "new-token-hash", nil, sqlmock.AnyArg(), sqlmock.AnyArg(), session.ExpiresAt.UTC())
			if tc.insertErr != nil {
				insert.WillReturnError(tc.insertErr)
			} else {
				// The new account may differ from the account being replaced.
				insert.WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(20))
				revoke := mock.ExpectQuery("UPDATE sessions SET revoked_at = NOW\\(\\) WHERE token_hash = \\$1 AND revoked_at IS NULL RETURNING user_id").WithArgs("old-token-hash")
				if tc.revokeErr != nil {
					revoke.WillReturnError(tc.revokeErr)
				} else {
					revoke.WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(10))
					event := mock.ExpectExec("INSERT INTO outbox_events").WithArgs(sqlmock.AnyArg(), int64(10), events.UserSessionsInvalidated, []byte(`{"user_id":"10"}`), int16(10))
					if tc.outboxErr != nil {
						event.WillReturnError(tc.outboxErr)
					} else {
						event.WillReturnResult(sqlmock.NewResult(0, 1))
					}
				}
			}
			failed := tc.insertErr != nil || (tc.revokeErr != nil && !errors.Is(tc.revokeErr, sql.ErrNoRows)) || tc.outboxErr != nil
			if failed {
				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}
			err = NewPGSessionRepository(db).CreateSession(context.Background(), session, "old-token-hash")
			if (err != nil) != failed {
				t.Fatalf("unexpected replacement result: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
