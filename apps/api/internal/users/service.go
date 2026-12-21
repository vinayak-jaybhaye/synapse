package users

import (
	"context"
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
	"github.com/synapse/api/internal/blocks"
	"github.com/synapse/api/internal/errors"
	"github.com/synapse/api/internal/media"
	"github.com/synapse/api/internal/permissions"
)

type Service interface {
	GetUserByID(ctx context.Context, id int64) (*User, error)
	GetUserGuilds(ctx context.Context, userID int64) ([]UserGuildDTO, error)
	GetDMs(ctx context.Context, userID int64) ([]DMChannelResponse, error)
	CreateDM(ctx context.Context, creatorID, recipientID int64) (*DMChannelResponse, error)
	GetUserProfile(ctx context.Context, requesterID, targetID int64) (*UserProfile, error)
	GenerateAvatarUploadURL(ctx context.Context, userID int64, req *media.UploadRequest) (*media.UploadResponse, error)
	GenerateBannerUploadURL(ctx context.Context, userID int64, req *media.UploadRequest) (*media.UploadResponse, error)
	UpdateProfile(ctx context.Context, userID int64, req *UpdateUserRequest) (*User, error)
	SearchUsers(ctx context.Context, query string) ([]UserSummary, error)
}

type service struct {
	repo          Repository
	mediaService  media.Service
	rdb           *redis.Client
	permService   permissions.Service
	blocksService blocks.Service
}

func NewService(repo Repository, mediaService media.Service, rdb *redis.Client, permService permissions.Service, blocksService blocks.Service) Service {
	return &service{repo: repo, mediaService: mediaService, rdb: rdb, permService: permService, blocksService: blocksService}
}

func (s *service) GetUserByID(ctx context.Context, id int64) (*User, error) {
	u, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, errors.NewNotFound("user not found")
	}
	return u, nil
}

func (s *service) GetUserGuilds(ctx context.Context, userID int64) ([]UserGuildDTO, error) {
	guilds, err := s.repo.ListGuilds(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Dynamic injection of unread counts from Redis
	for i := range guilds {
		gID := guilds[i].ID
		key := fmt.Sprintf("unread:%d:%d", userID, gID)
		val, err := s.rdb.Get(ctx, key).Result()
		if err == nil {
			if count, err := strconv.Atoi(val); err == nil {
				guilds[i].UnreadCount = count
			}
		}
	}

	// Resolve permissions
	var guildIDs []int64
	for _, g := range guilds {
		guildIDs = append(guildIDs, g.ID)
	}
	permsMap, err := s.permService.ResolveBatchGuildPermissions(ctx, guildIDs, userID)
	if err == nil {
		for i, g := range guilds {
			if perm, ok := permsMap[g.ID]; ok {
				guilds[i].Permissions = fmt.Sprintf("%d", perm)
			}
		}
	}

	return guilds, nil
}

func (s *service) GetDMs(ctx context.Context, userID int64) ([]DMChannelResponse, error) {
	return s.repo.ListDMs(ctx, userID)
}

func (s *service) CreateDM(ctx context.Context, creatorID, recipientID int64) (*DMChannelResponse, error) {
	if creatorID == recipientID {
		return nil, errors.NewBadRequest("cannot create a DM channel with yourself")
	}

	// Verify recipient user exists
	recipient, err := s.repo.GetByID(ctx, recipientID)
	if err != nil {
		return nil, err
	}
	if recipient == nil {
		return nil, errors.NewNotFound("recipient user not found")
	}

	canDM, err := s.blocksService.CanDM(ctx, creatorID, recipientID)
	if err != nil {
		return nil, err
	}
	if !canDM {
		return nil, errors.NewForbidden("cannot create DM: you cannot create DMs with this user")
	}

	channelID, err := s.repo.CreateOrGetDM(ctx, creatorID, recipientID)
	if err != nil {
		return nil, err
	}

	var displayName, avatarKey, bannerKey, bio string
	if recipient.DisplayName != nil {
		displayName = *recipient.DisplayName
	}
	if recipient.AvatarKey != nil {
		avatarKey = *recipient.AvatarKey
	}
	if recipient.BannerKey != nil {
		bannerKey = *recipient.BannerKey
	}
	if recipient.Bio != nil {
		bio = *recipient.Bio
	}

	return &DMChannelResponse{
		ChannelID: channelID,
		Recipient: UserSummary{
			ID:          recipient.ID,
			Username:    recipient.Username,
			DisplayName: displayName,
			AvatarKey:   avatarKey,
			BannerKey:   bannerKey,
			Bio:         bio,
		},
	}, nil
}

func (s *service) GetUserProfile(ctx context.Context, requesterID, targetID int64) (*UserProfile, error) {
	profile, err := s.repo.GetUserProfile(ctx, requesterID, targetID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, errors.NewNotFound("user profile not found")
	}
	return profile, nil
}

func (s *service) GenerateAvatarUploadURL(ctx context.Context, userID int64, req *media.UploadRequest) (*media.UploadResponse, error) {
	req.Category = media.CategoryAvatar
	return s.mediaService.GenerateUploadURL(ctx, userID, userID, req)
}

func (s *service) GenerateBannerUploadURL(ctx context.Context, userID int64, req *media.UploadRequest) (*media.UploadResponse, error) {
	req.Category = media.CategoryBanner
	return s.mediaService.GenerateUploadURL(ctx, userID, userID, req)
}

func (s *service) UpdateProfile(ctx context.Context, userID int64, req *UpdateUserRequest) (*User, error) {
	u, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, errors.NewNotFound("user not found")
	}

	if req.DisplayName != nil {
		if *req.DisplayName == "" {
			u.DisplayName = nil
		} else {
			u.DisplayName = req.DisplayName
		}
	}
	if req.Bio != nil {
		u.Bio = req.Bio
	}

	var keysToDelete []string
	var usedUploads []*media.PendingUpload

	if req.RemoveAvatar != nil && *req.RemoveAvatar {
		if u.AvatarKey != nil && media.ObjectKeyMatchesScope(media.CategoryAvatar, userID, *u.AvatarKey) {
			keysToDelete = append(keysToDelete, *u.AvatarKey)
		}
		u.AvatarKey = nil
	} else if req.AvatarUploadID != nil {
		upload, err := s.mediaService.MarkScopedUploadComplete(ctx, *req.AvatarUploadID, userID, media.CategoryAvatar, userID)
		if err != nil {
			return nil, err
		}
		if u.AvatarKey != nil && media.ObjectKeyMatchesScope(media.CategoryAvatar, userID, *u.AvatarKey) && *u.AvatarKey != upload.ObjectKey {
			keysToDelete = append(keysToDelete, *u.AvatarKey)
		}
		u.AvatarKey = &upload.ObjectKey
		usedUploads = append(usedUploads, upload)
	}

	if req.RemoveBanner != nil && *req.RemoveBanner {
		if u.BannerKey != nil && media.ObjectKeyMatchesScope(media.CategoryBanner, userID, *u.BannerKey) {
			keysToDelete = append(keysToDelete, *u.BannerKey)
		}
		u.BannerKey = nil
	} else if req.BannerUploadID != nil {
		upload, err := s.mediaService.MarkScopedUploadComplete(ctx, *req.BannerUploadID, userID, media.CategoryBanner, userID)
		if err != nil {
			return nil, err
		}
		if u.BannerKey != nil && media.ObjectKeyMatchesScope(media.CategoryBanner, userID, *u.BannerKey) && *u.BannerKey != upload.ObjectKey {
			keysToDelete = append(keysToDelete, *u.BannerKey)
		}
		u.BannerKey = &upload.ObjectKey
		usedUploads = append(usedUploads, upload)
	}

	err = s.repo.UpdateUser(ctx, u, usedUploads)
	if err != nil {
		return nil, err
	}

	// Async/best-effort clean up of old files in storage
	for _, key := range keysToDelete {
		_ = s.mediaService.DeleteObject(ctx, key)
	}

	return u, nil
}

func (s *service) SearchUsers(ctx context.Context, query string) ([]UserSummary, error) {
	if !utf8.ValidString(query) || utf8.RuneCountInString(query) > 100 {
		return nil, errors.NewBadRequest("search query exceeds length limit")
	}
	if query == "" {
		return []UserSummary{}, nil
	}

	// Limit to 20 results maximum
	return s.repo.SearchUsers(ctx, query, 20)
}
