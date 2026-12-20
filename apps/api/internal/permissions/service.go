package permissions

import (
	"context"

	shared "github.com/synapse/permissions"
)

// RoleRepository defines the interface to interact with roles in the storage layer.
type RoleRepository interface {
	// GetMemberRoles retrieves all roles assigned to a user in a guild, including the default @everyone role.
	GetMemberRoles(ctx context.Context, guildID int64, userID int64) ([]Role, error)

	// IsMember checks if a user is a member of the guild.
	IsMember(ctx context.Context, guildID int64, userID int64) (bool, error)

	// GetGuildOwner retrieves the owner ID of the guild.
	GetGuildOwner(ctx context.Context, guildID int64) (int64, error)
}

// ChannelPermissionRepository defines the interface to interact with channel overrides in the storage layer.
type ChannelPermissionRepository interface {
	// GetRoleOverrides retrieves all role-specific permission overrides for a channel.
	GetRoleOverrides(ctx context.Context, channelID int64) ([]ChannelRolePermission, error)
	// GetGuildChannelOverrides returns overrides grouped by active channel within
	// the requested guild. A channel without overrides still has a map entry.
	GetGuildChannelOverrides(ctx context.Context, guildID int64, channelIDs []int64) (map[int64][]ChannelRolePermission, error)

	// GetChannelGuildID retrieves the guild ID of the channel, returning ErrChannelNotFound if not found.
	GetChannelGuildID(ctx context.Context, channelID int64) (int64, error)
}

// Service defines the interface for verifying user permissions at guild and channel levels.
type Service interface {
	// ResolveGuildPermissions aggregates all guild-level permissions for a user.
	ResolveGuildPermissions(ctx context.Context, guildID int64, userID int64) (Permission, error)

	// ResolveChannelPermissions calculates final channel permissions after applying overrides to guild permissions.
	ResolveChannelPermissions(ctx context.Context, guildID int64, channelID int64, userID int64) (Permission, error)

	// HasGuildPermission checks if a user has a specific guild-level permission.
	HasGuildPermission(ctx context.Context, guildID int64, userID int64, perm Permission) (bool, error)

	// HasChannelPermission checks if a user has a specific channel-level permission.
	HasChannelPermission(ctx context.Context, guildID int64, channelID int64, userID int64, perm Permission) (bool, error)

	// ResolveBatchGuildPermissions aggregates guild-level permissions for multiple guilds.
	ResolveBatchGuildPermissions(ctx context.Context, guildIDs []int64, userID int64) (map[int64]Permission, error)

	// ResolveBatchChannelPermissions calculates final channel permissions for multiple channels in a guild.
	ResolveBatchChannelPermissions(ctx context.Context, guildID int64, userID int64, channelIDs []int64) (map[int64]Permission, error)
}

type permissionsService struct {
	roleRepo    RoleRepository
	channelRepo ChannelPermissionRepository
}

// NewService creates a new permissions Service with the given repository dependencies.
func NewService(roleRepo RoleRepository, channelRepo ChannelPermissionRepository) Service {
	return &permissionsService{
		roleRepo:    roleRepo,
		channelRepo: channelRepo,
	}
}

// resolveGuildRoles loads a member's roles once and delegates the permission
// calculation to the shared engine. Owners retain their existing bypass.
func (s *permissionsService) resolveGuildRoles(ctx context.Context, guildID, userID int64) ([]Role, Permission, error) {
	ownerID, err := s.roleRepo.GetGuildOwner(ctx, guildID)
	if err != nil {
		return nil, 0, err
	}
	if ownerID == userID {
		return nil, shared.ResolveGuildPermissions(nil, true), nil
	}

	isMember, err := s.roleRepo.IsMember(ctx, guildID, userID)
	if err != nil {
		return nil, 0, err
	}
	if !isMember {
		return nil, 0, ErrMemberNotFound
	}

	roles, err := s.roleRepo.GetMemberRoles(ctx, guildID, userID)
	if err != nil {
		return nil, 0, err
	}
	return roles, shared.ResolveGuildPermissions(roles, false), nil
}

// ResolveGuildPermissions aggregates all roles assigned to the member and applies Administrator overrides.
func (s *permissionsService) ResolveGuildPermissions(ctx context.Context, guildID, userID int64) (Permission, error) {
	_, mask, err := s.resolveGuildRoles(ctx, guildID, userID)
	return mask, err
}

// ResolveChannelPermissions calculates final channel permissions using base permissions and channel role overrides.
func (s *permissionsService) ResolveChannelPermissions(ctx context.Context, guildID, channelID, userID int64) (Permission, error) {
	chGuildID, err := s.channelRepo.GetChannelGuildID(ctx, channelID)
	if err != nil {
		return 0, err
	}
	if chGuildID != guildID {
		return 0, ErrChannelNotFound
	}

	roles, base, err := s.resolveGuildRoles(ctx, guildID, userID)
	if err != nil {
		return 0, err
	}
	if HasPermission(base, ADMINISTRATOR) {
		return base, nil
	}

	overrides, err := s.channelRepo.GetRoleOverrides(ctx, channelID)
	if err != nil {
		return 0, err
	}
	return shared.ResolveChannelPermissions(base, roles, shared.IndexChannelOverrides(overrides)), nil
}

// HasGuildPermission checks if a user has a specific guild-level permission.
func (s *permissionsService) HasGuildPermission(ctx context.Context, guildID int64, userID int64, perm Permission) (bool, error) {
	mask, err := s.ResolveGuildPermissions(ctx, guildID, userID)
	if err != nil {
		return false, err
	}
	return HasPermission(mask, perm), nil
}

// HasChannelPermission checks if a user has a specific channel-level permission.
func (s *permissionsService) HasChannelPermission(ctx context.Context, guildID int64, channelID int64, userID int64, perm Permission) (bool, error) {
	mask, err := s.ResolveChannelPermissions(ctx, guildID, channelID, userID)
	if err != nil {
		return false, err
	}
	return HasPermission(mask, perm), nil
}

func (s *permissionsService) ResolveBatchGuildPermissions(ctx context.Context, guildIDs []int64, userID int64) (map[int64]Permission, error) {
	result := make(map[int64]Permission)
	for _, gid := range guildIDs {
		perm, err := s.ResolveGuildPermissions(ctx, gid, userID)
		if err != nil {
			continue
		}
		result[gid] = perm
	}
	return result, nil
}

func (s *permissionsService) ResolveBatchChannelPermissions(ctx context.Context, guildID, userID int64, channelIDs []int64) (map[int64]Permission, error) {
	result := make(map[int64]Permission)

	roles, base, err := s.resolveGuildRoles(ctx, guildID, userID)
	if err != nil {
		return nil, err
	}

	// Validate channel ownership and load overrides in a single database query,
	// including for owners and administrators who bypass channel overrides.
	channelOverrides, err := s.channelRepo.GetGuildChannelOverrides(ctx, guildID, channelIDs)
	if err != nil {
		return nil, err
	}

	if HasPermission(base, ADMINISTRATOR) {
		for cid := range channelOverrides {
			result[cid] = base
		}
		return result, nil
	}

	for cid, overrides := range channelOverrides {
		result[cid] = shared.ResolveChannelPermissions(base, roles, shared.IndexChannelOverrides(overrides))
	}

	return result, nil
}
