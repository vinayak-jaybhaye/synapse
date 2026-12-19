package roles

import "github.com/synapse/permissions"

// ResolveMemberPermissions adapts the role repository's persistence model to
// the shared permission engine used by the API and gateway.
func ResolveMemberPermissions(memberRoles []Role) permissions.Permission {
	roles := make([]permissions.Role, 0, len(memberRoles))
	for _, role := range memberRoles {
		roles = append(roles, permissions.Role{
			ID:          role.ID,
			Permissions: permissions.Permission(role.Permissions),
			IsDefault:   role.IsDefault,
		})
	}
	return permissions.ResolveGuildPermissions(roles, false)
}
