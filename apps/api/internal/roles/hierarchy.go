package roles

import "context"

// CanModerateMember compares the highest roles of the moderator and target.
func CanModerateMember(ctx context.Context, repo interface {
	GetGuildOwner(context.Context, int64) (int64, error)
	GetMemberRoles(context.Context, int64, int64) ([]Role, error)
}, guildID, requesterUserID, targetUserID int64) (bool, error) {
	ownerID, err := repo.GetGuildOwner(ctx, guildID)
	if err != nil {
		return false, err
	}

	// Owner can bypass hierarchy checks
	if requesterUserID == ownerID {
		return true, nil
	}

	// Owner can never be targeted
	if targetUserID == ownerID {
		return false, nil
	}

	// Fetch requester roles
	reqRoles, err := repo.GetMemberRoles(ctx, guildID, requesterUserID)
	if err != nil {
		return false, err
	}

	// Fetch target roles
	targetRoles, err := repo.GetMemberRoles(ctx, guildID, targetUserID)
	if err != nil {
		return false, err
	}

	var maxReqPos int = -1
	for _, r := range reqRoles {
		if r.Position > maxReqPos {
			maxReqPos = r.Position
		}
	}

	var maxTargetPos int = -1
	for _, r := range targetRoles {
		if r.Position > maxTargetPos {
			maxTargetPos = r.Position
		}
	}

	return maxReqPos > maxTargetPos, nil
}
