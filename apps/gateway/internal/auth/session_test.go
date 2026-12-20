package auth

import (
	"context"
	"errors"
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
		{"missing session", sqlmock.NewRows([]string{"user_id", "expires_at", "revoked_at", "status"}), nil, true},
		{"expired", sqlmock.NewRows([]string{"user_id", "expires_at", "revoked_at", "status"}).AddRow(1, time.Now().Add(-time.Hour), nil, "ACTIVE"), nil, true},
		{"revoked session", sqlmock.NewRows([]string{"user_id", "expires_at", "revoked_at", "status"}).AddRow(1, time.Now().Add(time.Hour), time.Now(), "ACTIVE"), nil, true},
		{"revoked device", sqlmock.NewRows([]string{"user_id", "expires_at", "revoked_at", "status"}).AddRow(1, time.Now().Add(time.Hour), nil, "REVOKED"), nil, true},
		{"storage failure", nil, errors.New("database unavailable"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			expectation := mock.ExpectQuery("SELECT s.user_id, s.expires_at, s.revoked_at, d.status")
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
