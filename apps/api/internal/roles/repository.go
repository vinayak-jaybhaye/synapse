package roles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/synapse/api/internal/events"
	"github.com/synapse/api/internal/snowflake"
)

type Repository interface {
	GetByID(ctx context.Context, id int64) (*Role, error)
	ListRoles(ctx context.Context, guildID int64) ([]Role, error)
	Create(ctx context.Context, role *Role) error
	Update(ctx context.Context, role *Role) error
	Delete(ctx context.Context, guildID, id int64) error
	AddMemberRole(ctx context.Context, guildID, userID, roleID int64) error
	RemoveMemberRole(ctx context.Context, guildID, userID, roleID int64) error
	GetMemberRoles(ctx context.Context, guildID, userID int64) ([]Role, error)
	GetGuildOwner(ctx context.Context, guildID int64) (int64, error)
	IsGuildOwnerOrMember(ctx context.Context, guildID, userID int64) (bool, error)
	GetMaxPosition(ctx context.Context, guildID int64) (int, error)
}

type pgRepository struct {
	db *sql.DB
}

func NewPGRepository(db *sql.DB) Repository {
	return &pgRepository{db: db}
}

func (r *pgRepository) GetByID(ctx context.Context, id int64) (*Role, error) {
	query := `SELECT id, guild_id, name, color, position, permissions, is_default, is_hoisted, version FROM roles WHERE id = $1`
	var rl Role
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&rl.ID, &rl.GuildID, &rl.Name, &rl.Color, &rl.Position, &rl.Permissions, &rl.IsDefault, &rl.IsHoisted, &rl.Version,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get role by id: %w", err)
	}
	return &rl, nil
}

func (r *pgRepository) ListRoles(ctx context.Context, guildID int64) ([]Role, error) {
	query := `SELECT id, guild_id, name, color, position, permissions, is_default, is_hoisted, version FROM roles WHERE guild_id = $1 ORDER BY position DESC`
	rows, err := r.db.QueryContext(ctx, query, guildID)
	if err != nil {
		return nil, fmt.Errorf("failed to list roles: %w", err)
	}
	defer rows.Close()

	var list []Role
	for rows.Next() {
		var rl Role
		if err := rows.Scan(&rl.ID, &rl.GuildID, &rl.Name, &rl.Color, &rl.Position, &rl.Permissions, &rl.IsDefault, &rl.IsHoisted, &rl.Version); err != nil {
			return nil, fmt.Errorf("failed to scan role row: %w", err)
		}
		list = append(list, rl)
	}
	return list, nil
}

// mutateWithEvent commits each role mutation and its invalidation event atomically.
// Idempotent assignment/removal retries only produce events when data changes.
func (r *pgRepository) mutateWithEvent(ctx context.Context, guildID int64, eventType string, payload any, query string, args ...any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed > 0 {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO outbox_events (id, aggregate_type, aggregate_id, event_type, payload, status, partition_key)
			VALUES ($1, 'guild', $2, $3, $4, 0, $5)
		`, snowflake.GenerateID(), guildID, eventType, data, int16(guildID%16))
		if err != nil {
			return fmt.Errorf("failed to insert role outbox event: %w", err)
		}
	}
	return tx.Commit()
}

func (r *pgRepository) Create(ctx context.Context, rl *Role) error {
	query := `INSERT INTO roles (id, guild_id, name, color, position, permissions, is_default, is_hoisted, version)
	          VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
	return r.mutateWithEvent(ctx, rl.GuildID, events.GuildRoleCreate, rl, query,
		rl.ID, rl.GuildID, rl.Name, rl.Color, rl.Position, rl.Permissions, rl.IsDefault, rl.IsHoisted, rl.Version)
}

func (r *pgRepository) Update(ctx context.Context, rl *Role) error {
	query := `UPDATE roles SET name = $1, color = $2, position = $3, permissions = $4, is_hoisted = $5, version = version + 1 WHERE id = $6 AND guild_id = $7`
	payload := map[string]string{
		"id": strconv.FormatInt(rl.ID, 10), "guild_id": strconv.FormatInt(rl.GuildID, 10),
		"permissions": strconv.FormatInt(rl.Permissions, 10),
	}
	return r.mutateWithEvent(ctx, rl.GuildID, events.GuildRoleUpdate, payload, query,
		rl.Name, rl.Color, rl.Position, rl.Permissions, rl.IsHoisted, rl.ID, rl.GuildID)
}

func (r *pgRepository) Delete(ctx context.Context, guildID, id int64) error {
	payload := map[string]string{"id": strconv.FormatInt(id, 10), "guild_id": strconv.FormatInt(guildID, 10)}
	return r.mutateWithEvent(ctx, guildID, events.GuildRoleDelete, payload,
		`DELETE FROM roles WHERE id = $1 AND guild_id = $2`, id, guildID)
}

func (r *pgRepository) AddMemberRole(ctx context.Context, guildID, userID, roleID int64) error {
	payload := map[string]string{"guild_id": strconv.FormatInt(guildID, 10), "user_id": strconv.FormatInt(userID, 10)}
	return r.mutateWithEvent(ctx, guildID, events.GuildMemberUpdate, payload,
		`INSERT INTO member_roles (guild_id, user_id, role_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, guildID, userID, roleID)
}

func (r *pgRepository) RemoveMemberRole(ctx context.Context, guildID, userID, roleID int64) error {
	payload := map[string]string{"guild_id": strconv.FormatInt(guildID, 10), "user_id": strconv.FormatInt(userID, 10)}
	return r.mutateWithEvent(ctx, guildID, events.GuildMemberUpdate, payload,
		`DELETE FROM member_roles WHERE guild_id = $1 AND user_id = $2 AND role_id = $3`, guildID, userID, roleID)
}

func (r *pgRepository) GetMemberRoles(ctx context.Context, guildID, userID int64) ([]Role, error) {
	query := `
		SELECT r.id, r.guild_id, r.name, r.color, r.position, r.permissions, r.is_default, r.is_hoisted, r.version 
		FROM roles r
		INNER JOIN member_roles mr ON r.id = mr.role_id AND r.guild_id = mr.guild_id
		WHERE mr.guild_id = $1 AND mr.user_id = $2
		UNION
		SELECT id, guild_id, name, color, position, permissions, is_default, is_hoisted, version
		FROM roles
		WHERE guild_id = $1 AND is_default = TRUE
			AND EXISTS (SELECT 1 FROM guild_members WHERE guild_id = $1 AND user_id = $2)
		ORDER BY position DESC
	`
	rows, err := r.db.QueryContext(ctx, query, guildID, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get member roles: %w", err)
	}
	defer rows.Close()

	var list []Role
	for rows.Next() {
		var rl Role
		if err := rows.Scan(&rl.ID, &rl.GuildID, &rl.Name, &rl.Color, &rl.Position, &rl.Permissions, &rl.IsDefault, &rl.IsHoisted, &rl.Version); err != nil {
			return nil, fmt.Errorf("failed to scan member role row: %w", err)
		}
		list = append(list, rl)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read member roles: %w", err)
	}
	return list, nil
}

func (r *pgRepository) GetGuildOwner(ctx context.Context, guildID int64) (int64, error) {
	query := `SELECT owner_id FROM guilds WHERE id = $1 AND deleted_at IS NULL`
	var ownerID int64
	err := r.db.QueryRowContext(ctx, query, guildID).Scan(&ownerID)
	if err != nil {
		return 0, fmt.Errorf("failed to fetch guild owner: %w", err)
	}
	return ownerID, nil
}

func (r *pgRepository) IsGuildOwnerOrMember(ctx context.Context, guildID, userID int64) (bool, error) {
	query := `
		SELECT EXISTS (
			SELECT 1 FROM guilds g
			WHERE g.id = $1 AND g.deleted_at IS NULL
				AND (g.owner_id = $2 OR EXISTS (
					SELECT 1 FROM guild_members gm WHERE gm.guild_id = g.id AND gm.user_id = $2
				))
		)
	`
	var allowed bool
	if err := r.db.QueryRowContext(ctx, query, guildID, userID).Scan(&allowed); err != nil {
		return false, fmt.Errorf("failed to verify guild access: %w", err)
	}
	return allowed, nil
}

func (r *pgRepository) GetMaxPosition(ctx context.Context, guildID int64) (int, error) {
	query := `SELECT COALESCE(MAX(position), 0) FROM roles WHERE guild_id = $1`
	var maxPos int
	err := r.db.QueryRowContext(ctx, query, guildID).Scan(&maxPos)
	if err != nil {
		return 0, fmt.Errorf("failed to get max role position: %w", err)
	}
	return maxPos, nil
}
