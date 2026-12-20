package auth

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestValidateSessionDistinguishesInvalidCredentialsFromStorageFailure(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rows     *sqlmock.Rows
		queryErr error
		invalid  bool
	}{
		{"missing session", sqlmock.NewRows([]string{"id", "user_id", "device_id", "expires_at", "revoked_at", "status"}), nil, true},
		{"expired", sqlmock.NewRows([]string{"id", "user_id", "device_id", "expires_at", "revoked_at", "status"}).AddRow(10, 1, 20, time.Now().Add(-time.Hour), nil, "ACTIVE"), nil, true},
		{"revoked session", sqlmock.NewRows([]string{"id", "user_id", "device_id", "expires_at", "revoked_at", "status"}).AddRow(10, 1, 20, time.Now().Add(time.Hour), time.Now(), "ACTIVE"), nil, true},
		{"revoked device", sqlmock.NewRows([]string{"id", "user_id", "device_id", "expires_at", "revoked_at", "status"}).AddRow(10, 1, 20, time.Now().Add(time.Hour), nil, "REVOKED"), nil, true},
		{"storage failure", nil, errors.New("database unavailable"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			expectation := mock.ExpectQuery("SELECT s.id, s.user_id, s.device_id, s.expires_at, s.revoked_at, d.status")
			if tc.queryErr != nil {
				expectation.WillReturnError(tc.queryErr)
			} else {
				expectation.WillReturnRows(tc.rows)
			}
			_, err = ValidateSession(context.Background(), db, "fixture-token")
			if err == nil || errors.Is(err, ErrInvalidSession) != tc.invalid {
				t.Fatalf("unexpected validation error %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestActiveSessionsUsesUTCExpirationComparison(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	expires := time.Now().UTC().Add(time.Hour)
	mock.ExpectQuery(regexp.QuoteMeta("AND s.expires_at > (NOW() AT TIME ZONE 'UTC') AND d.status = 'ACTIVE'")).
		WithArgs("{10}").WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "device_id", "expires_at"}).AddRow(10, 1, 20, expires))
	active, err := ActiveSessions(context.Background(), db, []int64{10})
	if err != nil {
		t.Fatal(err)
	}
	if !active[10].ExpiresAt.Equal(expires) {
		t.Fatalf("unexpected expiration: %v", active[10])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
