package messages

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
	"github.com/synapse/api/internal/audit"
	"github.com/synapse/api/internal/blocks"
	"github.com/synapse/api/internal/channels"
	"github.com/synapse/api/internal/errors"
	"github.com/synapse/api/internal/events"
	"github.com/synapse/api/internal/media"
	"github.com/synapse/api/internal/permissions"
	"github.com/synapse/api/internal/snowflake"
)

// Service defines the interface for core message actions.
type Service interface {
	GetMessages(ctx context.Context, channelID, userID, beforeID int64, limit int) ([]MessageResponse, error)
	SendMessage(ctx context.Context, channelID, userID int64, req *CreateMessageRequest) (*MessageResponse, error)
	EditMessage(ctx context.Context, channelID, messageID, userID int64, req *UpdateMessageRequest) (*MessageResponse, error)
	DeleteMessage(ctx context.Context, channelID, messageID, userID int64) error
	SyncReadState(ctx context.Context, channelID, userID, lastReadMessageID int64) error
	AddMessageReaction(ctx context.Context, channelID, messageID, userID int64, emoji string) error
	RemoveMessageReaction(ctx context.Context, channelID, messageID, userID int64, emoji string) error
	GenerateAttachmentUploadURL(ctx context.Context, channelID, userID int64, req *media.UploadRequest) (*media.UploadResponse, error)
	GetAttachmentDownloadURL(ctx context.Context, channelID, attachmentID, userID int64) (string, error)
}

type service struct {
	repo              Repository
	channelRepo       channels.Repository
	permissionService permissions.Service
	mediaService      media.Service
	blocksService     blocks.Service
	rdb               *redis.Client
	eventBus          events.EventBus
	auditService      audit.Service
}

// NewService creates a new messages Service using clean architecture dependencies.
func NewService(repo Repository, channelRepo channels.Repository, permissionService permissions.Service, mediaService media.Service, blocksService blocks.Service, rdb *redis.Client, bus events.EventBus, auditService audit.Service) Service {
	return &service{
		repo:              repo,
		channelRepo:       channelRepo,
		permissionService: permissionService,
		mediaService:      mediaService,
		blocksService:     blocksService,
		rdb:               rdb,
		eventBus:          bus,
		auditService:      auditService,
	}
}

// verifyChannelAccess checks that a user has access to a channel (view & specified permissions for guild channels; member verification for DMs).
func (s *service) verifyChannelAccess(ctx context.Context, channelID, userID int64, perms ...permissions.Permission) (*channels.Channel, error) {
	ch, err := s.channelRepo.GetByID(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if ch == nil || ch.DeletedAt != nil {
		return nil, errors.NewNotFound("channel not found")
	}

	if ch.GuildID != nil {
		// Voice channels have a text chat; categories do not contain messages.
		if ch.Type != 0 && ch.Type != 1 {
			return nil, errors.NewNotFound("message channel not found")
		}
		// Guild Channel: Verify permission bitmask through the permissions engine
		mask, err := s.permissionService.ResolveChannelPermissions(ctx, *ch.GuildID, channelID, userID)
		if stderrors.Is(err, permissions.ErrMemberNotFound) {
			return nil, errors.NewForbidden("access denied: not a guild member")
		}
		if stderrors.Is(err, permissions.ErrChannelNotFound) {
			return nil, errors.NewNotFound("channel not found")
		}
		if err != nil {
			return nil, errors.NewInternal("could not resolve channel permissions")
		}
		if !permissions.HasPermission(mask, permissions.VIEW_CHANNEL) || !permissions.HasAllPermissions(mask, perms...) {
			return nil, errors.NewForbidden("access denied: insufficient permissions in this channel")
		}
	} else {
		if ch.Type != 3 {
			return nil, errors.NewNotFound("message channel not found")
		}
		// DM Channel: Verify direct conversation membership
		isParticipant, err := s.repo.IsDMParticipant(ctx, channelID, userID)
		if err != nil {
			return nil, err
		}
		if !isParticipant {
			return nil, errors.NewForbidden("access denied: not a participant in this DM channel")
		}
	}

	return ch, nil
}

func (s *service) GetMessages(ctx context.Context, channelID, userID, beforeID int64, limit int) ([]MessageResponse, error) {
	_, err := s.verifyChannelAccess(ctx, channelID, userID, permissions.VIEW_CHANNEL, permissions.READ_MESSAGE_HISTORY)
	if err != nil {
		return nil, err
	}

	if limit <= 0 || limit > 100 {
		limit = 50
	}

	return s.repo.ListMessagesCursor(ctx, channelID, userID, beforeID, limit)
}

func (s *service) SendMessage(ctx context.Context, channelID, userID int64, req *CreateMessageRequest) (*MessageResponse, error) {
	// 1. Content and Attachment Validation
	if len(req.AttachmentUploadIDs) > 10 || len(req.Mentions) > 100 {
		return nil, errors.NewBadRequest("message exceeds attachment or mention limit")
	}
	hasContent := len(req.Content) > 0
	hasAttachments := len(req.AttachmentUploadIDs) > 0

	if !hasContent && !hasAttachments {
		return nil, errors.NewBadRequest("message must contain content or attachments")
	}
	if len(req.Content) > 2000 {
		return nil, ErrContentTooLong
	}

	// 2. Channel Authorization Verification
	required := []permissions.Permission{permissions.SEND_MESSAGES}
	if hasAttachments {
		required = append(required, permissions.ATTACH_FILES)
	}
	if req.ReplyToMessageID != nil {
		required = append(required, permissions.READ_MESSAGE_HISTORY)
	}
	ch, err := s.verifyChannelAccess(ctx, channelID, userID, required...)
	if err != nil {
		return nil, err
	}

	// 2.5. Block Verification for DMs
	if ch.GuildID == nil {
		otherID, err := s.repo.GetDMOtherParticipant(ctx, channelID, userID)
		if err != nil {
			return nil, err
		}
		canDM, err := s.blocksService.CanDM(ctx, userID, otherID)
		if err != nil {
			return nil, err
		}
		if !canDM {
			return nil, errors.NewForbidden("you can no longer send messages to this user")
		}
	}

	// 3. Optional Reply Parent Validation
	if req.ReplyToMessageID != nil {
		parent, err := s.repo.GetByID(ctx, channelID, *req.ReplyToMessageID)
		if err != nil {
			return nil, err
		}
		if parent == nil || parent.ChannelID != channelID {
			return nil, ErrReplyTargetNotFound
		}
	}

	// 4. Construct Message
	msg := &Message{
		ID:               snowflake.GenerateID(),
		ChannelID:        channelID,
		AuthorID:         userID,
		ReplyToMessageID: req.ReplyToMessageID,
		MessageType:      0,
		Content:          req.Content,
		Metadata:         nil,
		CreatedAt:        time.Now(),
	}

	// 5. Consume Attachments and Persist
	uploadIDs := make([]int64, 0, len(req.AttachmentUploadIDs))
	seenUploads := make(map[int64]struct{}, len(req.AttachmentUploadIDs))
	for _, idStr := range req.AttachmentUploadIDs {
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || id <= 0 {
			return nil, errors.NewBadRequest("invalid attachment upload ID format")
		}
		if _, exists := seenUploads[id]; exists {
			return nil, errors.NewBadRequest("duplicate attachment upload ID")
		}
		seenUploads[id] = struct{}{}
		uploadIDs = append(uploadIDs, id)
	}

	response, err := s.repo.CreateMessageWithAttachments(ctx, msg, uploadIDs)
	if err != nil {
		return nil, err
	}

	// 6. Extract mentions and persist to message_mentions
	var mentionedUserIDs []int64
	for _, idStr := range req.Mentions {
		if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			mentionedUserIDs = append(mentionedUserIDs, id)
			s.repo.InsertMention(ctx, response.ID, channelID, id)
		}
	}

	// 7. Publish Event
	if s.eventBus != nil {
		s.eventBus.Publish(events.DomainEventMessageCreated{
			Ctx:              context.Background(), // fire and forget
			MessageID:        response.ID,
			ChannelID:        channelID,
			AuthorID:         userID,
			GuildID:          ch.GuildID,
			Content:          req.Content,
			ReplyToID:        req.ReplyToMessageID,
			MentionedUserIDs: mentionedUserIDs,
		})
	}

	return response, nil
}

func (s *service) EditMessage(ctx context.Context, channelID, messageID, userID int64, req *UpdateMessageRequest) (*MessageResponse, error) {
	// 1. Content Length Validation
	if len(req.Content) == 0 {
		return nil, ErrContentEmpty
	}
	if len(req.Content) > 2000 {
		return nil, ErrContentTooLong
	}

	// 2. Verify current write access before looking up the message.
	ch, err := s.verifyChannelAccess(ctx, channelID, userID, permissions.SEND_MESSAGES)
	if err != nil {
		return nil, err
	}
	msg, err := s.repo.GetByID(ctx, channelID, messageID)
	if err != nil {
		return nil, err
	}
	if msg == nil || msg.ChannelID != channelID {
		return nil, errors.NewNotFound("message not found")
	}

	// 3.5. Block Verification for DMs
	if ch.GuildID == nil {
		otherID, err := s.repo.GetDMOtherParticipant(ctx, channelID, userID)
		if err != nil {
			return nil, err
		}
		canDM, err := s.blocksService.CanDM(ctx, userID, otherID)
		if err != nil {
			return nil, err
		}
		if !canDM {
			return nil, errors.NewForbidden("cannot edit message: you can no longer edit messages in this chat")
		}
	}

	// 4. Verify Requester is Message Author
	if msg.AuthorID != userID {
		return nil, errors.NewForbidden("cannot edit other user's message")
	}

	msg.Content = req.Content
	editedAt := time.Now()
	msg.EditedAt = &editedAt

	response := &MessageResponse{
		ID:               msg.ID,
		ChannelID:        msg.ChannelID,
		AuthorID:         msg.AuthorID,
		Author:           msg.Author,
		ReplyToMessageID: msg.ReplyToMessageID,
		ReplyPreview:     msg.ReplyPreview,
		MessageType:      msg.MessageType,
		Content:          msg.Content,
		CreatedAt:        msg.CreatedAt,
		EditedAt:         msg.EditedAt,
		Attachments:      msg.Attachments,
	}

	payloadBytes, _ := json.Marshal(response)
	event := &OutboxEvent{
		AggregateType: "channel",
		AggregateID:   channelID,
		EventType:     "MESSAGE_UPDATE",
		Payload:       payloadBytes,
		PartitionKey:  int16(channelID % 16),
	}

	if err := s.repo.Update(ctx, msg, event); err != nil {
		return nil, err
	}

	return response, nil
}

func (s *service) DeleteMessage(ctx context.Context, channelID, messageID, userID int64) error {
	ch, err := s.verifyChannelAccess(ctx, channelID, userID)
	if err != nil {
		return err
	}
	msg, err := s.repo.GetByID(ctx, channelID, messageID)
	if err != nil {
		return err
	}
	if msg == nil || msg.ChannelID != channelID {
		return errors.NewNotFound("message not found")
	}

	// 3. Verify Deletion Permissions
	if msg.AuthorID != userID {
		// Non-authors can never delete other users' messages in DM channels
		if ch.GuildID == nil {
			return errors.NewForbidden("cannot delete another user's message in a DM")
		}

		// In Guild Channels, deleting someone else's message requires MANAGE_MESSAGES permission
		mask, err := s.permissionService.ResolveChannelPermissions(ctx, *ch.GuildID, channelID, userID)
		if err != nil {
			return err
		}
		if !permissions.HasAllPermissions(mask, permissions.VIEW_CHANNEL, permissions.MANAGE_MESSAGES) {
			return errors.NewForbidden("insufficient permissions to delete message")
		}
	}

	type DeletePayload struct {
		ID        int64 `json:"id,string"`
		ChannelID int64 `json:"channel_id,string"`
	}

	payloadBytes, _ := json.Marshal(DeletePayload{
		ID:        messageID,
		ChannelID: channelID,
	})

	event := &OutboxEvent{
		AggregateType: "channel",
		AggregateID:   channelID,
		EventType:     "MESSAGE_DELETE",
		Payload:       payloadBytes,
		PartitionKey:  int16(channelID % 16),
	}

	isModDelete := msg.AuthorID != userID && ch.GuildID != nil

	err = s.repo.SoftDelete(ctx, messageID, event)
	if err == nil && isModDelete && s.auditService != nil {
		authorUsername := msg.Author.Username
		_ = s.auditService.NewEntry().
			Guild(*ch.GuildID).
			ActorID(ctx, userID).
			Action(audit.ActionMessageDelete).
			TargetResource(audit.TargetMessage, &messageID, fmt.Sprintf("Message %d", messageID)).
			Metadata("channel_id", strconv.FormatInt(channelID, 10)).
			Metadata("channel_name", ch.Name).
			Metadata("author_id", strconv.FormatInt(msg.AuthorID, 10)).
			Metadata("author_username", authorUsername).
			Metadata("message_id", strconv.FormatInt(messageID, 10)).
			Log(ctx)
	}

	return err
}

func (s *service) SyncReadState(ctx context.Context, channelID, userID, lastReadMessageID int64) error {
	// 1. Verify access to channel
	_, err := s.verifyChannelAccess(ctx, channelID, userID, permissions.VIEW_CHANNEL)
	if err != nil {
		return err
	}

	// 2. Update read receipt cache in Redis (Source of Truth for unread checks)
	redisKey := fmt.Sprintf("channel_reads:%d", userID)
	field := strconv.FormatInt(channelID, 10)
	val := strconv.FormatInt(lastReadMessageID, 10)

	if s.rdb != nil {
		err = s.rdb.HSet(ctx, redisKey, field, val).Err()
		if err != nil {
			return fmt.Errorf("failed to write read marker to redis cache: %w", err)
		}
	}

	return nil
}

func (s *service) AddMessageReaction(ctx context.Context, channelID, messageID, userID int64, emoji string) error {
	if emoji == "" || !utf8.ValidString(emoji) || utf8.RuneCountInString(emoji) > 32 {
		return errors.NewBadRequest("invalid reaction emoji")
	}
	ch, err := s.verifyChannelAccess(ctx, channelID, userID, permissions.VIEW_CHANNEL, permissions.ADD_REACTIONS)
	if err != nil {
		return err
	}

	msg, err := s.repo.GetByID(ctx, channelID, messageID)
	if err != nil {
		return err
	}
	if msg == nil || msg.ChannelID != channelID {
		return errors.NewNotFound("message not found")
	}

	// 3.5. Block Verification for reactions
	if ch.GuildID == nil {
		otherID, err := s.repo.GetDMOtherParticipant(ctx, channelID, userID)
		if err != nil {
			return err
		}
		canDM, err := s.blocksService.CanDM(ctx, userID, otherID)
		if err != nil {
			return err
		}
		if !canDM {
			return errors.NewForbidden("cannot react to message: you can no longer react in this chat")
		}
	} else {
		// In a Guild, you cannot react to a message if you blocked the author or if they blocked you
		if msg.AuthorID != userID {
			isBlocked, err := s.blocksService.CheckMutualBlock(ctx, userID, msg.AuthorID)
			if err != nil {
				return err
			}
			if isBlocked {
				return errors.NewForbidden("cannot react to message: you can no longer react in this chat")
			}
		}
	}

	type ReactionPayload struct {
		MessageID int64  `json:"message_id,string"`
		ChannelID int64  `json:"channel_id,string"`
		UserID    int64  `json:"user_id,string"`
		Emoji     string `json:"emoji"`
	}
	payloadBytes, _ := json.Marshal(ReactionPayload{
		MessageID: messageID,
		ChannelID: channelID,
		UserID:    userID,
		Emoji:     emoji,
	})
	event := &OutboxEvent{
		AggregateType: "channel",
		AggregateID:   channelID,
		EventType:     "MESSAGE_REACTION_ADD",
		Payload:       payloadBytes,
		PartitionKey:  int16(channelID % 16),
	}

	err = s.repo.AddReaction(ctx, messageID, userID, emoji, event)
	if err == nil && s.eventBus != nil {
		s.eventBus.Publish(events.DomainEventReactionAdded{
			Ctx:       context.Background(),
			MessageID: messageID,
			ChannelID: channelID,
			AuthorID:  msg.AuthorID,
			UserID:    userID,
			GuildID:   ch.GuildID,
			Emoji:     emoji,
		})
	}
	return err
}

func (s *service) RemoveMessageReaction(ctx context.Context, channelID, messageID, userID int64, emoji string) error {
	if emoji == "" || !utf8.ValidString(emoji) || utf8.RuneCountInString(emoji) > 32 {
		return errors.NewBadRequest("invalid reaction emoji")
	}
	_, err := s.verifyChannelAccess(ctx, channelID, userID, permissions.VIEW_CHANNEL)
	if err != nil {
		return err
	}

	msg, err := s.repo.GetByID(ctx, channelID, messageID)
	if err != nil {
		return err
	}
	if msg == nil || msg.ChannelID != channelID {
		return errors.NewNotFound("message not found")
	}

	type ReactionPayload struct {
		MessageID int64  `json:"message_id,string"`
		ChannelID int64  `json:"channel_id,string"`
		UserID    int64  `json:"user_id,string"`
		Emoji     string `json:"emoji"`
	}
	payloadBytes, _ := json.Marshal(ReactionPayload{
		MessageID: messageID,
		ChannelID: channelID,
		UserID:    userID,
		Emoji:     emoji,
	})
	event := &OutboxEvent{
		AggregateType: "channel",
		AggregateID:   channelID,
		EventType:     "MESSAGE_REACTION_REMOVE",
		Payload:       payloadBytes,
		PartitionKey:  int16(channelID % 16),
	}

	return s.repo.RemoveReaction(ctx, messageID, userID, emoji, event)
}

func (s *service) GenerateAttachmentUploadURL(ctx context.Context, channelID, userID int64, req *media.UploadRequest) (*media.UploadResponse, error) {
	// 1. Verify channel access and ATTACH_FILES permission
	ch, err := s.verifyChannelAccess(ctx, channelID, userID, permissions.SEND_MESSAGES, permissions.ATTACH_FILES)
	if err != nil {
		return nil, err
	}
	if ch.GuildID == nil {
		otherID, err := s.repo.GetDMOtherParticipant(ctx, channelID, userID)
		if err != nil {
			return nil, err
		}
		allowed, err := s.blocksService.CanDM(ctx, userID, otherID)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, errors.NewForbidden("you can no longer send messages to this user")
		}
	}

	// 2. Force the correct category regardless of what the client sent
	req.Category = media.CategoryAttachment

	// 3. Delegate to Media service
	return s.mediaService.GenerateUploadURL(ctx, userID, channelID, req)
}

func (s *service) GetAttachmentDownloadURL(ctx context.Context, channelID, attachmentID, userID int64) (string, error) {
	// Authorize access to stored message content before looking up the attachment.
	if _, err := s.verifyChannelAccess(ctx, channelID, userID, permissions.READ_MESSAGE_HISTORY); err != nil {
		return "", err
	}
	attachment, err := s.repo.GetAttachment(ctx, channelID, attachmentID)
	if err != nil {
		return "", err
	}
	if attachment == nil || !media.ObjectKeyMatchesScope(media.CategoryAttachment, channelID, attachment.StorageKey) {
		return "", errors.NewNotFound("attachment not found")
	}

	// 3. Generate a short-lived download URL (15 minutes)
	url, err := s.mediaService.GenerateDownloadURL(ctx, attachment.StorageKey, 15*time.Minute)
	if err != nil {
		return "", fmt.Errorf("failed to generate download url: %w", err)
	}

	return url.DownloadURL, nil
}
