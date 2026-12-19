package permissions

// ResolveGuildPermissions combines the member's assigned roles, including the
// default role. The caller is responsible for verifying guild membership.
func ResolveGuildPermissions(roles []Role, isOwner bool) Permission {
	var mask Permission
	if isOwner {
		mask = ADMINISTRATOR
	} else {
		for _, role := range roles {
			mask |= role.Permissions
		}
	}
	return expandAdministrator(mask)
}

func expandAdministrator(mask Permission) Permission {
	if HasPermission(mask, ADMINISTRATOR) {
		for _, permission := range allPermissions {
			mask |= permission
		}
	}
	return mask
}

// ResolveChannelPermissions applies overrides for the member's roles to their
// effective guild permissions. The default role is evaluated first, then the
// combined custom-role overrides, with allows taking precedence within a tier.
func ResolveChannelPermissions(base Permission, roles []Role, overrides map[int64]ChannelRolePermission) Permission {
	if HasPermission(base, ADMINISTRATOR) {
		return expandAdministrator(base)
	}

	var everyoneAllow, everyoneDeny, rolesAllow, rolesDeny Permission
	for _, role := range roles {
		override, ok := overrides[role.ID]
		if !ok {
			continue
		}
		if role.IsDefault {
			everyoneAllow |= override.AllowPermissions
			everyoneDeny |= override.DenyPermissions
		} else {
			rolesAllow |= override.AllowPermissions
			rolesDeny |= override.DenyPermissions
		}
	}

	return ApplyRoleOverrides(base, everyoneAllow, everyoneDeny, rolesAllow, rolesDeny)
}

// IndexChannelOverrides creates a lookup by role ID for one channel. The same
// lookup can be reused for every member when evaluating a batch of users.
func IndexChannelOverrides(overrides []ChannelRolePermission) map[int64]ChannelRolePermission {
	byRole := make(map[int64]ChannelRolePermission, len(overrides))
	for _, override := range overrides {
		byRole[override.RoleID] = override
	}
	return byRole
}

// ApplyRoleOverrides also supports callers that aggregate role override masks
// in a database query, such as the gateway's initial subscription resolver.
func ApplyRoleOverrides(base, everyoneAllow, everyoneDeny, rolesAllow, rolesDeny Permission) Permission {
	if HasPermission(base, ADMINISTRATOR) {
		return expandAdministrator(base)
	}
	base = ApplyChannelOverrides(base, everyoneAllow, everyoneDeny)
	return ApplyChannelOverrides(base, rolesAllow, rolesDeny)
}
