// Package auth handles user session validation for WebSocket connections.
package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

var ErrInvalidSession = errors.New("invalid session")

type Session struct {
	ID        int64
	UserID    int64
	DeviceID  int64
	ExpiresAt time.Time
}

// ValidateSession validates the client's token when they connect to the gateway.
func ValidateSession(ctx context.Context, db *sql.DB, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrInvalidSession
	}
	// 1. Hash the incoming token
	// Session tokens are stored in the database as SHA-256 hashes for security.
	// We hash the incoming token so we can query the matching database record.
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])

	// 2. Retrieve session and device status
	query := `
		SELECT s.id, s.user_id, s.device_id, s.expires_at, s.revoked_at, d.status
		FROM sessions s
		INNER JOIN devices d ON s.device_id = d.id AND s.user_id = d.user_id
		WHERE s.token_hash = $1
	`
	var session Session
	var revokedAt *time.Time
	var deviceStatus string

	err := db.QueryRowContext(ctx, query, tokenHash).Scan(&session.ID, &session.UserID, &session.DeviceID, &session.ExpiresAt, &revokedAt, &deviceStatus)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Session{}, fmt.Errorf("%w: session not found", ErrInvalidSession)
		}
		return Session{}, err
	}

	// 3. Validation checks
	if revokedAt != nil {
		return Session{}, fmt.Errorf("%w: session revoked", ErrInvalidSession)
	}
	if !time.Now().Before(session.ExpiresAt) {
		return Session{}, fmt.Errorf("%w: session expired", ErrInvalidSession)
	}
	if deviceStatus != "ACTIVE" {
		return Session{}, fmt.Errorf("%w: device revoked", ErrInvalidSession)
	}

	// 4. Update session and device activity timestamps in the database
	// To prevent writing to the database on every reconnect attempt if a client is
	// rapidly reconnecting, we only write the update if the stored activity is older
	// than 5 minutes (enforced by the conditional WHERE clause).
	_, _ = db.ExecContext(ctx, `
		UPDATE sessions
		SET last_used_at = NOW()
		WHERE token_hash = $1 AND last_used_at < NOW() - INTERVAL '5 minutes'
	`, tokenHash)

	_, _ = db.ExecContext(ctx, `
		UPDATE devices
		SET last_seen_at = NOW()
		WHERE id = (SELECT device_id FROM sessions WHERE token_hash = $1) AND last_seen_at < NOW() - INTERVAL '5 minutes'
	`, tokenHash)

	return session, nil
}

// ActiveSessions returns only existing, unexpired sessions on active devices.
// Missing IDs are invalid credentials; query failures are reported separately.
func ActiveSessions(ctx context.Context, db *sql.DB, ids []int64) (map[int64]Session, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT s.id, s.user_id, s.device_id, s.expires_at
		FROM sessions s
		JOIN devices d ON s.device_id = d.id AND s.user_id = d.user_id
		WHERE s.id = ANY($1) AND s.revoked_at IS NULL
		  AND s.expires_at > (NOW() AT TIME ZONE 'UTC') AND d.status = 'ACTIVE'
	`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	active := make(map[int64]Session)
	for rows.Next() {
		var session Session
		if err := rows.Scan(&session.ID, &session.UserID, &session.DeviceID, &session.ExpiresAt); err != nil {
			return nil, err
		}
		active[session.ID] = session
	}
	return active, rows.Err()
}
