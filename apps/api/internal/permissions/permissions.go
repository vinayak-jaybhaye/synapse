package permissions

import shared "github.com/synapse/permissions"

// These functions keep existing API domain callers on the shared engine.
func HasPermission(mask, perm Permission) bool {
	return shared.HasPermission(mask, perm)
}

func AddPermission(mask, perm Permission) Permission {
	return shared.AddPermission(mask, perm)
}

func RemovePermission(mask, perm Permission) Permission {
	return shared.RemovePermission(mask, perm)
}

func ApplyChannelOverrides(base, allow, deny Permission) Permission {
	return shared.ApplyChannelOverrides(base, allow, deny)
}

func HasAllPermissions(mask Permission, perms ...Permission) bool {
	return shared.HasAllPermissions(mask, perms...)
}

func HasAnyPermission(mask Permission, perms ...Permission) bool {
	return shared.HasAnyPermission(mask, perms...)
}
