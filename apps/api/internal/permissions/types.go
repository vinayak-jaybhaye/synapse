package permissions

import shared "github.com/synapse/permissions"

// Keep the API service types and constants compatible with existing domain callers.
type Permission = shared.Permission
type Role = shared.Role
type ChannelRolePermission = shared.ChannelRolePermission

const (
	CREATE_INSTANT_INVITE = shared.CREATE_INSTANT_INVITE
	KICK_MEMBERS          = shared.KICK_MEMBERS
	BAN_MEMBERS           = shared.BAN_MEMBERS
	ADMINISTRATOR         = shared.ADMINISTRATOR
	MANAGE_CHANNELS       = shared.MANAGE_CHANNELS
	MANAGE_GUILD          = shared.MANAGE_GUILD
	ADD_REACTIONS         = shared.ADD_REACTIONS
	VIEW_AUDIT_LOG        = shared.VIEW_AUDIT_LOG
	VIEW_CHANNEL          = shared.VIEW_CHANNEL
	SEND_MESSAGES         = shared.SEND_MESSAGES
	MANAGE_MESSAGES       = shared.MANAGE_MESSAGES
	EMBED_LINKS           = shared.EMBED_LINKS
	ATTACH_FILES          = shared.ATTACH_FILES
	READ_MESSAGE_HISTORY  = shared.READ_MESSAGE_HISTORY
	MENTION_EVERYONE      = shared.MENTION_EVERYONE
	CONNECT               = shared.CONNECT
	SPEAK                 = shared.SPEAK
	MUTE_MEMBERS          = shared.MUTE_MEMBERS
	DEAFEN_MEMBERS        = shared.DEAFEN_MEMBERS
	MOVE_MEMBERS          = shared.MOVE_MEMBERS
	CHANGE_NICKNAME       = shared.CHANGE_NICKNAME
	MANAGE_NICKNAMES      = shared.MANAGE_NICKNAMES
	MANAGE_ROLES          = shared.MANAGE_ROLES
)

var PermissionNames = shared.PermissionNames

func PermissionName(p Permission) string {
	return shared.PermissionName(p)
}

func PermissionsToStrings(mask Permission) []string {
	return shared.PermissionsToStrings(mask)
}
