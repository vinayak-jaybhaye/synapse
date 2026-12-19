package websocket

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"
	"github.com/synapse/permissions"
)

// ResolveInitialSubscriptions resolves all visible channels and guild memberships
// for one user in a single database snapshot. Only the user's assigned roles and
// each guild's default role contribute to the permission aggregates.
func ResolveInitialSubscriptions(ctx context.Context, db *sql.DB, userID int64) (channelIDs, guildIDs []int64, err error) {
	query := `
		WITH memberships AS (
			SELECT g.id AS guild_id, g.owner_id
			FROM guild_members gm
			JOIN guilds g ON g.id = gm.guild_id
			WHERE gm.user_id = $1 AND g.deleted_at IS NULL
			UNION
			SELECT id, owner_id FROM guilds WHERE owner_id = $1 AND deleted_at IS NULL
		), user_roles AS (
			SELECT r.guild_id, r.id, r.permissions, r.is_default
			FROM roles r
			JOIN memberships m ON m.guild_id = r.guild_id
			WHERE r.is_default IS TRUE OR EXISTS (
				SELECT 1 FROM member_roles mr
				WHERE mr.guild_id = r.guild_id AND mr.role_id = r.id AND mr.user_id = $1
			)
		), guild_permissions AS (
			SELECT guild_id, bit_or(permissions) AS permissions
			FROM user_roles
			GROUP BY guild_id
		), channel_overrides AS (
			SELECT c.id AS channel_id,
				bit_or(o.allow_permissions) FILTER (WHERE r.is_default IS TRUE) AS everyone_allow,
				bit_or(o.deny_permissions) FILTER (WHERE r.is_default IS TRUE) AS everyone_deny,
				bit_or(o.allow_permissions) FILTER (WHERE r.is_default IS NOT TRUE) AS roles_allow,
				bit_or(o.deny_permissions) FILTER (WHERE r.is_default IS NOT TRUE) AS roles_deny
			FROM channel_role_permissions o
			JOIN channels c ON c.id = o.channel_id
			JOIN user_roles r ON r.id = o.role_id AND r.guild_id = c.guild_id
			WHERE c.deleted_at IS NULL
			GROUP BY c.id
		)
		SELECT m.guild_id, c.id, m.owner_id = $1,
			COALESCE(gp.permissions, 0), COALESCE(o.everyone_allow, 0), COALESCE(o.everyone_deny, 0),
			COALESCE(o.roles_allow, 0), COALESCE(o.roles_deny, 0)
		FROM memberships m
		LEFT JOIN guild_permissions gp ON gp.guild_id = m.guild_id
		LEFT JOIN channels c ON c.guild_id = m.guild_id AND c.deleted_at IS NULL
		LEFT JOIN channel_overrides o ON o.channel_id = c.id
		UNION ALL
		SELECT NULL, c.id, FALSE, 0, 0, 0, 0, 0
		FROM direct_conversations dc
		JOIN channels c ON c.id = dc.channel_id
		WHERE (dc.user1_id = $1 OR dc.user2_id = $1)
			AND c.guild_id IS NULL AND c.deleted_at IS NULL
	`
	rows, err := db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	seenGuilds := make(map[int64]bool)
	for rows.Next() {
		var guildID, channelID sql.NullInt64
		var isOwner bool
		var base, everyoneAllow, everyoneDeny, rolesAllow, rolesDeny int64
		if err := rows.Scan(&guildID, &channelID, &isOwner, &base, &everyoneAllow, &everyoneDeny, &rolesAllow, &rolesDeny); err != nil {
			return nil, nil, err
		}

		if guildID.Valid && !seenGuilds[guildID.Int64] {
			guildIDs = append(guildIDs, guildID.Int64)
			seenGuilds[guildID.Int64] = true
		}
		if !channelID.Valid {
			continue
		}

		// DM rows have already been restricted to the user's active conversations.
		if !guildID.Valid || isOwner {
			channelIDs = append(channelIDs, channelID.Int64)
			continue
		}

		mask := permissions.ApplyRoleOverrides(permissions.Permission(base), permissions.Permission(everyoneAllow), permissions.Permission(everyoneDeny), permissions.Permission(rolesAllow), permissions.Permission(rolesDeny))
		if permissions.HasPermission(mask, permissions.VIEW_CHANNEL) {
			channelIDs = append(channelIDs, channelID.Int64)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	return channelIDs, guildIDs, nil
}

// ResolveChannelAccess uses the same lookup and permission rules as the batch
// resolver, avoiding a separate permission implementation for one user.
func ResolveChannelAccess(ctx context.Context, db *sql.DB, userID, channelID int64) (permissions.Permission, error) {
	result, err := ResolveChannelAccessBatch(ctx, db, []int64{userID}, channelID)
	if err != nil {
		return 0, err
	}
	return result[userID], nil
}

// ResolveChannelAccessBatch loads the role assignments and channel overrides
// for multiple users together. Membership and DM participation are validated
// here; the shared engine calculates their effective permissions.
func ResolveChannelAccessBatch(ctx context.Context, db *sql.DB, userIDs []int64, channelID int64) (map[int64]permissions.Permission, error) {
	result := make(map[int64]permissions.Permission)
	if len(userIDs) == 0 {
		return result, nil
	}

	var guildID sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT guild_id FROM channels WHERE id = $1 AND deleted_at IS NULL`, channelID).Scan(&guildID)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}

	if !guildID.Valid {
		var user1, user2 int64
		err := db.QueryRowContext(ctx, `SELECT user1_id, user2_id FROM direct_conversations WHERE channel_id = $1`, channelID).Scan(&user1, &user2)
		if errors.Is(err, sql.ErrNoRows) {
			return result, nil
		}
		if err != nil {
			return nil, err
		}
		for _, userID := range userIDs {
			if userID == user1 || userID == user2 {
				result[userID] = permissions.VIEW_CHANNEL
			}
		}
		return result, nil
	}

	var ownerID int64
	err = db.QueryRowContext(ctx, `SELECT owner_id FROM guilds WHERE id = $1 AND deleted_at IS NULL`, guildID.Int64).Scan(&ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}

	// Owners bypass membership and channel overrides, as they do in the REST API.
	var memberIDs []int64
	for _, userID := range userIDs {
		if userID == ownerID {
			result[userID] = permissions.ResolveGuildPermissions(nil, true)
		} else {
			memberIDs = append(memberIDs, userID)
		}
	}
	if len(memberIDs) == 0 {
		return result, nil
	}

	membersRows, err := db.QueryContext(ctx, `
		SELECT user_id FROM guild_members WHERE guild_id = $1 AND user_id = ANY($2)
	`, guildID.Int64, pq.Array(memberIDs))
	if err != nil {
		return nil, err
	}
	defer membersRows.Close()

	memberRoles := make(map[int64][]permissions.Role)
	for membersRows.Next() {
		var userID int64
		if err := membersRows.Scan(&userID); err != nil {
			return nil, err
		}
		memberRoles[userID] = nil
	}
	if err := membersRows.Err(); err != nil {
		return nil, err
	}
	membersRows.Close()
	if len(memberRoles) == 0 {
		return result, nil
	}

	var defaultRole permissions.Role
	var defaultMask int64
	err = db.QueryRowContext(ctx, `
		SELECT id, permissions FROM roles WHERE guild_id = $1 AND is_default = TRUE
	`, guildID.Int64).Scan(&defaultRole.ID, &defaultMask)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		defaultRole.Permissions = permissions.Permission(defaultMask)
		defaultRole.IsDefault = true
		for userID := range memberRoles {
			memberRoles[userID] = []permissions.Role{defaultRole}
		}
	}

	// Load the custom roles of the requested users, restricted to this guild.
	rows, err := db.QueryContext(ctx, `
		SELECT mr.user_id, r.id, r.permissions
		FROM roles r
		INNER JOIN member_roles mr ON r.id = mr.role_id AND r.guild_id = mr.guild_id
		WHERE mr.guild_id = $1 AND mr.user_id = ANY($2) AND r.is_default IS NOT TRUE
	`, guildID.Int64, pq.Array(memberIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var userID, roleMask int64
		var role permissions.Role
		if err := rows.Scan(&userID, &role.ID, &roleMask); err != nil {
			return nil, err
		}
		if roles, member := memberRoles[userID]; member {
			role.Permissions = permissions.Permission(roleMask)
			memberRoles[userID] = append(roles, role)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// Skip the override query when every requested member is an administrator.
	basePermissions := make(map[int64]permissions.Permission)
	for userID, roles := range memberRoles {
		base := permissions.ResolveGuildPermissions(roles, false)
		if permissions.HasPermission(base, permissions.ADMINISTRATOR) {
			result[userID] = base
		} else {
			basePermissions[userID] = base
		}
	}
	if len(basePermissions) == 0 {
		return result, nil
	}

	overrideRows, err := db.QueryContext(ctx, `
		SELECT role_id, allow_permissions, deny_permissions FROM channel_role_permissions WHERE channel_id = $1
	`, channelID)
	if err != nil {
		return nil, err
	}
	defer overrideRows.Close()

	overrides := make(map[int64]permissions.ChannelRolePermission)
	for overrideRows.Next() {
		var allow, deny int64
		var override permissions.ChannelRolePermission
		if err := overrideRows.Scan(&override.RoleID, &allow, &deny); err != nil {
			return nil, err
		}
		override.ChannelID = channelID
		override.AllowPermissions = permissions.Permission(allow)
		override.DenyPermissions = permissions.Permission(deny)
		overrides[override.RoleID] = override
	}
	if err := overrideRows.Err(); err != nil {
		return nil, err
	}

	for userID, base := range basePermissions {
		result[userID] = permissions.ResolveChannelPermissions(base, memberRoles[userID], overrides)
	}
	return result, nil
}
