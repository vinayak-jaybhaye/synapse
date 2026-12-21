package voice

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// LiveKit refreshes connected participants' tokens for up to ten minutes.
// Retain the last known grant long enough to revoke a token after departure,
// including the verification library's one-minute clock tolerance.
const grantRetention = 11 * time.Minute

var errGrantRevoking = errors.New("voice credential revocation is pending")

// Grant identifies a participant's outstanding LiveKit credentials.
// Generation stays stable across authorized token refreshes and changes after revocation.
type Grant struct {
	GuildID, ChannelID, UserID int64
	Generation                 string
	CanSpeak                   bool
	Revoked                    bool
}

type GrantStore interface {
	Remember(context.Context, Grant) (Grant, error)
	Get(context.Context, int64, int64, int64) (*Grant, error)
	List(context.Context, int64) ([]Grant, error)
	MarkRevoked(context.Context, Grant) error
	Forget(context.Context, Grant) error
	Expire(context.Context) error
}

type pgGrantStore struct{ db *sql.DB }

func NewPGGrantStore(db *sql.DB) GrantStore { return &pgGrantStore{db: db} }

func (r *pgGrantStore) Remember(ctx context.Context, grant Grant) (Grant, error) {
	// Keep a generation for the lifetime of outstanding credentials. A new
	// generation prevents a revoked token from becoming valid after access returns.
	err := r.db.QueryRowContext(ctx, `INSERT INTO voice_join_grants(guild_id,channel_id,user_id,generation,can_speak,expires_at)
		VALUES($1,$2,$3,$4,$5,$6)
		ON CONFLICT (guild_id,channel_id,user_id) DO UPDATE SET
		generation=CASE WHEN voice_join_grants.expires_at > NOW() THEN voice_join_grants.generation ELSE EXCLUDED.generation END,
		can_speak=CASE WHEN voice_join_grants.expires_at > NOW() THEN voice_join_grants.can_speak OR EXCLUDED.can_speak ELSE EXCLUDED.can_speak END,
		revoked=FALSE,
		expires_at=GREATEST(voice_join_grants.expires_at, EXCLUDED.expires_at)
		WHERE NOT voice_join_grants.revoked OR voice_join_grants.expires_at <= NOW()
		RETURNING generation,can_speak`, grant.GuildID, grant.ChannelID, grant.UserID, uuid.NewString(), grant.CanSpeak, time.Now().Add(grantRetention)).Scan(&grant.Generation, &grant.CanSpeak)
	if errors.Is(err, sql.ErrNoRows) {
		return Grant{}, errGrantRevoking
	}
	return grant, err
}

func (r *pgGrantStore) Get(ctx context.Context, guildID, channelID, userID int64) (*Grant, error) {
	grant := Grant{GuildID: guildID, ChannelID: channelID, UserID: userID}
	err := r.db.QueryRowContext(ctx, `SELECT generation,can_speak,revoked FROM voice_join_grants
		WHERE guild_id=$1 AND channel_id=$2 AND user_id=$3 AND expires_at>NOW()`, guildID, channelID, userID).Scan(&grant.Generation, &grant.CanSpeak, &grant.Revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &grant, nil
}

func (r *pgGrantStore) List(ctx context.Context, guildID int64) ([]Grant, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT guild_id,channel_id,user_id,generation,can_speak,revoked FROM voice_join_grants
		WHERE expires_at>NOW() AND ($1::bigint=0 OR guild_id=$1)`, guildID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var grants []Grant
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.GuildID, &g.ChannelID, &g.UserID, &g.Generation, &g.CanSpeak, &g.Revoked); err != nil {
			return nil, err
		}
		grants = append(grants, g)
	}
	return grants, rows.Err()
}

// MarkRevoked makes old credentials unusable before attempting network removal.
// The row remains a retry record until the remote removal succeeds or it expires.
func (r *pgGrantStore) MarkRevoked(ctx context.Context, grant Grant) error {
	_, err := r.db.ExecContext(ctx, `UPDATE voice_join_grants SET revoked=TRUE WHERE guild_id=$1 AND channel_id=$2 AND user_id=$3 AND generation=$4`, grant.GuildID, grant.ChannelID, grant.UserID, grant.Generation)
	return err
}

func (r *pgGrantStore) Forget(ctx context.Context, grant Grant) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM voice_join_grants WHERE guild_id=$1 AND channel_id=$2 AND user_id=$3 AND generation=$4`, grant.GuildID, grant.ChannelID, grant.UserID, grant.Generation)
	return err
}

func (r *pgGrantStore) Expire(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM voice_join_grants WHERE expires_at <= NOW()`)
	return err
}
