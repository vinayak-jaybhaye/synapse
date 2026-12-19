package websocket

import (
	"context"
	"database/sql"
	"slices"

	"github.com/lib/pq"
	"github.com/synapse/permissions"
)

type subscriptionSnapshot struct {
	channelIDs []int64
	guildIDs   []int64
}

// ResolveInitialSubscriptions shares the same snapshot query as live reconciliation.
func ResolveInitialSubscriptions(ctx context.Context, db *sql.DB, userID int64) ([]int64, []int64, error) {
	snapshots, err := resolveSubscriptions(ctx, db, []int64{userID})
	if err != nil {
		return nil, nil, err
	}
	snapshot := snapshots[userID]
	return snapshot.channelIDs, snapshot.guildIDs, nil
}

// resolveSubscriptions computes all authorized subscriptions for the requested
// users in one database snapshot, including guilds without visible channels.
func resolveSubscriptions(ctx context.Context, db *sql.DB, userIDs []int64) (map[int64]subscriptionSnapshot, error) {
	result := make(map[int64]subscriptionSnapshot, len(userIDs))
	for _, userID := range userIDs {
		result[userID] = subscriptionSnapshot{}
	}
	seenGuilds := make(map[[2]int64]bool)
	err := readPermissionRows(ctx, db, permissionRowsQuery, userIDs, 0, func(row permissionRow) {
		snapshot := result[row.userID]
		if row.guildID.Valid {
			key := [2]int64{row.userID, row.guildID.Int64}
			if !seenGuilds[key] {
				snapshot.guildIDs = append(snapshot.guildIDs, row.guildID.Int64)
				seenGuilds[key] = true
			}
		}
		if row.channelID.Valid && permissions.HasPermission(row.mask, permissions.VIEW_CHANNEL) {
			snapshot.channelIDs = append(snapshot.channelIDs, row.channelID.Int64)
		}
		result[row.userID] = snapshot
	})
	if err != nil {
		return nil, err
	}
	for _, snapshot := range result {
		slices.Sort(snapshot.channelIDs)
		slices.Sort(snapshot.guildIDs)
	}
	return result, nil
}

type permissionRow struct {
	userID             int64
	guildID, channelID sql.NullInt64
	mask               permissions.Permission
}

const permissionRowsQuery = `
		WITH memberships AS (
			SELECT gm.user_id, g.id AS guild_id, g.owner_id
			FROM guild_members gm
			JOIN guilds g ON g.id = gm.guild_id
			WHERE gm.user_id = ANY($1) AND g.deleted_at IS NULL
			  AND ($2::bigint = 0 OR g.id = (SELECT guild_id FROM channels WHERE id = $2 AND deleted_at IS NULL))
			UNION
			SELECT owner_id, id, owner_id FROM guilds WHERE owner_id = ANY($1) AND deleted_at IS NULL
			  AND ($2::bigint = 0 OR id = (SELECT guild_id FROM channels WHERE id = $2 AND deleted_at IS NULL))
		), user_roles AS (
			SELECT m.user_id, r.guild_id, r.id, r.permissions, r.is_default
			FROM roles r
			JOIN memberships m ON m.guild_id = r.guild_id
			WHERE r.is_default IS TRUE OR EXISTS (
				SELECT 1 FROM member_roles mr
				WHERE mr.guild_id = r.guild_id AND mr.role_id = r.id AND mr.user_id = m.user_id
			)
		), guild_permissions AS (
			SELECT user_id, guild_id, bit_or(permissions) AS permissions
			FROM user_roles
			GROUP BY user_id, guild_id
		), channel_overrides AS (
			SELECT r.user_id, c.id AS channel_id,
				bit_or(o.allow_permissions) FILTER (WHERE r.is_default IS TRUE) AS everyone_allow,
				bit_or(o.deny_permissions) FILTER (WHERE r.is_default IS TRUE) AS everyone_deny,
				bit_or(o.allow_permissions) FILTER (WHERE r.is_default IS NOT TRUE) AS roles_allow,
				bit_or(o.deny_permissions) FILTER (WHERE r.is_default IS NOT TRUE) AS roles_deny
			FROM channel_role_permissions o
			JOIN channels c ON c.id = o.channel_id
			JOIN user_roles r ON r.id = o.role_id AND r.guild_id = c.guild_id
			WHERE c.deleted_at IS NULL AND ($2::bigint = 0 OR c.id = $2)
			GROUP BY r.user_id, c.id
		)
		SELECT m.user_id, m.guild_id, c.id, m.owner_id = m.user_id,
			COALESCE(gp.permissions, 0), COALESCE(o.everyone_allow, 0), COALESCE(o.everyone_deny, 0),
			COALESCE(o.roles_allow, 0), COALESCE(o.roles_deny, 0)
		FROM memberships m
		LEFT JOIN guild_permissions gp ON gp.guild_id = m.guild_id AND gp.user_id = m.user_id
		LEFT JOIN channels c ON c.guild_id = m.guild_id AND c.deleted_at IS NULL AND ($2::bigint = 0 OR c.id = $2)
		LEFT JOIN channel_overrides o ON o.channel_id = c.id AND o.user_id = m.user_id
		UNION ALL
		SELECT u.user_id, NULL, c.id, FALSE, 0, 0, 0, 0, 0
		FROM direct_conversations dc
		JOIN channels c ON c.id = dc.channel_id
		CROSS JOIN LATERAL (VALUES (dc.user1_id), (dc.user2_id)) AS u(user_id)
		WHERE u.user_id = ANY($1) AND c.guild_id IS NULL AND c.deleted_at IS NULL AND ($2::bigint = 0 OR c.id = $2)
	`

// readPermissionRows evaluates membership, roles and overrides from a single
// PostgreSQL statement. A channel ID limits the lookup to that channel's guild
// or DM, so fan-out does not resolve every subscription on every message.
func readPermissionRows(ctx context.Context, db *sql.DB, query string, userIDs []int64, channelID int64, visit func(permissionRow)) error {
	if len(userIDs) == 0 {
		return nil
	}
	rows, err := db.QueryContext(ctx, query, pq.Array(userIDs), channelID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var row permissionRow
		var isOwner bool
		var base, everyoneAllow, everyoneDeny, rolesAllow, rolesDeny int64
		if err := rows.Scan(&row.userID, &row.guildID, &row.channelID, &isOwner, &base, &everyoneAllow, &everyoneDeny, &rolesAllow, &rolesDeny); err != nil {
			return err
		}
		switch {
		case !row.guildID.Valid:
			row.mask = permissions.VIEW_CHANNEL
		case isOwner:
			row.mask = permissions.ResolveGuildPermissions(nil, true)
		default:
			row.mask = permissions.ApplyRoleOverrides(permissions.Permission(base), permissions.Permission(everyoneAllow), permissions.Permission(everyoneDeny), permissions.Permission(rolesAllow), permissions.Permission(rolesDeny))
		}
		visit(row)
	}
	return rows.Err()
}

// ResolveChannelAccess uses the same single-statement resolver as subscriptions.
func ResolveChannelAccess(ctx context.Context, db *sql.DB, userID, channelID int64) (permissions.Permission, error) {
	result, err := ResolveChannelAccessBatch(ctx, db, []int64{userID}, channelID)
	if err != nil {
		return 0, err
	}
	return result[userID], nil
}

// ResolveChannelAccessBatch returns effective masks for users of a single active
// channel. Missing membership, deleted channels and non-participating DM users
// have no permissions.
func ResolveChannelAccessBatch(ctx context.Context, db *sql.DB, userIDs []int64, channelID int64) (map[int64]permissions.Permission, error) {
	result := make(map[int64]permissions.Permission)
	if channelID <= 0 {
		return result, nil
	}
	err := readPermissionRows(ctx, db, permissionRowsQuery, userIDs, channelID, func(row permissionRow) {
		if row.channelID.Valid && row.channelID.Int64 == channelID {
			result[row.userID] = row.mask
		}
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Typing is permitted only in text channels and direct conversations with no
// block in either direction. Apply these filters to the same permission query
// so type, membership, roles and blocks are read in one database snapshot.
const typingPermissionRowsQuery = `
	SELECT resolved.* FROM (` + permissionRowsQuery + `
	) AS resolved(user_id, guild_id, channel_id, is_owner, base, everyone_allow, everyone_deny, roles_allow, roles_deny)
	JOIN channels c ON c.id = resolved.channel_id
	WHERE (c.guild_id IS NOT NULL AND c.type = 0)
	   OR (c.guild_id IS NULL AND c.type = 3 AND NOT EXISTS (
		SELECT 1 FROM direct_conversations dc
		JOIN user_blocks b ON (b.blocker_id = dc.user1_id AND b.blocked_id = dc.user2_id)
		                  OR (b.blocker_id = dc.user2_id AND b.blocked_id = dc.user1_id)
		WHERE dc.channel_id = c.id
	   ))
`

func resolveTypingAccess(ctx context.Context, db *sql.DB, userID, channelID int64) (bool, error) {
	if userID <= 0 || channelID <= 0 {
		return false, nil
	}
	allowed := false
	err := readPermissionRows(ctx, db, typingPermissionRowsQuery, []int64{userID}, channelID, func(row permissionRow) {
		if row.userID == userID && row.channelID.Valid && row.channelID.Int64 == channelID {
			// The query has already verified direct-conversation participation
			// and blocking. Guild channels require both view and send permissions.
			allowed = !row.guildID.Valid || permissions.HasAllPermissions(row.mask, permissions.VIEW_CHANNEL, permissions.SEND_MESSAGES)
		}
	})
	if err != nil {
		return false, err
	}
	return allowed, nil
}

// resolveGuildAccess checks the active guild and membership in the same query.
func resolveGuildAccess(ctx context.Context, db *sql.DB, userIDs []int64, guildID int64) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT gm.user_id FROM guild_members gm
		JOIN guilds g ON g.id = gm.guild_id
		WHERE g.id = $1 AND g.deleted_at IS NULL AND gm.user_id = ANY($2)
		UNION
		SELECT owner_id FROM guilds WHERE id = $1 AND deleted_at IS NULL AND owner_id = ANY($2)
	`, guildID, pq.Array(userIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64]bool)
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		result[userID] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
