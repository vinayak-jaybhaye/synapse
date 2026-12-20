package messages

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/synapse/api/internal/channels"
	domainErrors "github.com/synapse/api/internal/errors"
	"github.com/synapse/api/internal/media"
	"github.com/synapse/api/internal/permissions"
)

// mockMessageRepo implements Repository for testing.
type mockMessageRepo struct {
	messages            map[int64]*Message
	dmParticipants      map[string]bool // key: channelID:userID -> isMember
	outboxEvents        []*OutboxEvent
	createErr           error
	updateErr           error
	softDeleteErr       error
	isDMParticipant     bool
	listMessages        []MessageResponse
	listMessagesErr     error
	messageReads        int
	attachmentReads     int
	attachment          *Attachment
	attachmentChannelID int64
}

func (m *mockMessageRepo) GetDMOtherParticipant(ctx context.Context, channelID, userID int64) (int64, error) {
	return 2, nil
}

func (m *mockMessageRepo) GetByID(ctx context.Context, channelID, id int64) (*Message, error) {
	m.messageReads++
	if msg, ok := m.messages[id]; ok && msg.ChannelID == channelID {
		return msg, nil
	}
	return nil, nil
}

func (m *mockMessageRepo) ListMessagesCursor(ctx context.Context, channelID, userID, beforeID int64, limit int) ([]MessageResponse, error) {
	if m.listMessagesErr != nil {
		return nil, m.listMessagesErr
	}
	return m.listMessages, nil
}

func (m *mockMessageRepo) CreateMessageWithAttachments(ctx context.Context, msg *Message, uploadIDs []int64) (*MessageResponse, error) {
	if m.createErr != nil {
		return nil, m.createErr
	}
	m.messages[msg.ID] = msg
	event := &OutboxEvent{
		EventType: MessageCreatedEvent,
	}
	m.outboxEvents = append(m.outboxEvents, event)

	return &MessageResponse{
		ID:               msg.ID,
		Content:          msg.Content,
		ReplyToMessageID: msg.ReplyToMessageID,
	}, nil
}

func (m *mockMessageRepo) GetAttachment(ctx context.Context, channelID, attachmentID int64) (*Attachment, error) {
	m.attachmentReads++
	if m.attachment != nil && m.attachment.ID == attachmentID && m.attachmentChannelID == channelID {
		return m.attachment, nil
	}
	return nil, nil
}

func (m *mockMessageRepo) Update(ctx context.Context, msg *Message, event *OutboxEvent) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	m.messages[msg.ID] = msg
	if event != nil {
		m.outboxEvents = append(m.outboxEvents, event)
	}
	return nil
}

func (m *mockMessageRepo) SoftDelete(ctx context.Context, id int64, event *OutboxEvent) error {
	if m.softDeleteErr != nil {
		return m.softDeleteErr
	}
	delete(m.messages, id)
	if event != nil {
		m.outboxEvents = append(m.outboxEvents, event)
	}
	return nil
}

func (m *mockMessageRepo) AddReaction(ctx context.Context, messageID, userID int64, emoji string, event *OutboxEvent) error {
	if event != nil {
		m.outboxEvents = append(m.outboxEvents, event)
	}
	return nil
}

func (m *mockMessageRepo) RemoveReaction(ctx context.Context, messageID, userID int64, emoji string, event *OutboxEvent) error {
	if event != nil {
		m.outboxEvents = append(m.outboxEvents, event)
	}
	return nil
}

func (m *mockMessageRepo) UpdateReadStatePostgres(ctx context.Context, channelID, userID, lastReadMessageID int64) error {
	return nil
}

func (m *mockMessageRepo) IsDMParticipant(ctx context.Context, channelID int64, userID int64) (bool, error) {
	return m.isDMParticipant, nil
}

func (m *mockMessageRepo) GetUserSummary(ctx context.Context, userID int64) (*UserSummary, error) {
	return &UserSummary{ID: userID, Username: "testuser", DisplayName: "Test User"}, nil
}

func (m *mockMessageRepo) InsertMention(ctx context.Context, messageID, channelID, userID int64) error {
	return nil
}

// mockChannelRepo implements channels.Repository for testing.
type mockChannelRepo struct {
	channels map[int64]*channels.Channel
}

func (m *mockChannelRepo) GetByID(ctx context.Context, id int64) (*channels.Channel, error) {
	return m.channels[id], nil
}

func (m *mockChannelRepo) GetGuildIDForChannel(ctx context.Context, channelID int64) (int64, error) {
	ch, ok := m.channels[channelID]
	if !ok {
		return 0, errors.New("channel not found")
	}
	if ch.GuildID == nil {
		return 0, nil
	}
	return *ch.GuildID, nil
}

func (m *mockChannelRepo) ListGuildChannels(ctx context.Context, guildID int64) ([]channels.Channel, error) {
	return nil, nil
}

func (m *mockChannelRepo) Create(ctx context.Context, ch *channels.Channel, event *channels.OutboxEvent) error {
	return nil
}

func (m *mockChannelRepo) Update(ctx context.Context, ch *channels.Channel, event *channels.OutboxEvent) error {
	return nil
}

func (m *mockChannelRepo) SoftDelete(ctx context.Context, id int64, event *channels.OutboxEvent) error {
	return nil
}

func (m *mockChannelRepo) GetMaxPosition(ctx context.Context, guildID int64) (int, error) {
	return 0, nil
}

func (m *mockChannelRepo) GetRoleOverrides(ctx context.Context, channelID int64) ([]channels.ChannelRolePermissionOverride, error) {
	return nil, nil
}

func (m *mockChannelRepo) PutRoleOverride(ctx context.Context, override *channels.ChannelRolePermissionOverride, guildID int64) error {
	return nil
}

func (m *mockChannelRepo) DeleteRoleOverride(ctx context.Context, channelID, roleID int64, guildID int64) error {
	return nil
}

// mockPermissionsService implements permissions.Service for testing.
type mockPermissionsService struct {
	channelPerms map[int64]permissions.Permission // key: channelID -> permissions
}

func (m *mockPermissionsService) ResolveGuildPermissions(ctx context.Context, guildID int64, userID int64) (permissions.Permission, error) {
	return 0, nil
}

func (m *mockPermissionsService) ResolveChannelPermissions(ctx context.Context, guildID int64, channelID int64, userID int64) (permissions.Permission, error) {
	return m.channelPerms[channelID], nil
}

func (m *mockPermissionsService) HasGuildPermission(ctx context.Context, guildID int64, userID int64, perm permissions.Permission) (bool, error) {
	return false, nil
}

func (m *mockPermissionsService) HasChannelPermission(ctx context.Context, guildID int64, channelID int64, userID int64, perm permissions.Permission) (bool, error) {
	return false, nil
}

func (m *mockPermissionsService) ResolveBatchGuildPermissions(ctx context.Context, guildIDs []int64, userID int64) (map[int64]permissions.Permission, error) {
	return nil, nil
}

func (m *mockPermissionsService) ResolveBatchChannelPermissions(ctx context.Context, guildID, userID int64, channelIDs []int64) (map[int64]permissions.Permission, error) {
	return nil, nil
}

// mockMediaService implements media.Service for testing
type mockMediaService struct{ uploads, downloads int }

func (m *mockMediaService) GenerateUploadURL(ctx context.Context, userID, channelID int64, req *media.UploadRequest) (*media.UploadResponse, error) {
	m.uploads++
	return &media.UploadResponse{}, nil
}

func (m *mockMediaService) GenerateDownloadURL(ctx context.Context, objectKey string, expires time.Duration) (*media.DownloadResponse, error) {
	m.downloads++
	return &media.DownloadResponse{DownloadURL: "test-download"}, nil
}

func (m *mockMediaService) MarkUploadComplete(ctx context.Context, uploadID, userID int64) (*media.PendingUpload, error) {
	return nil, nil
}

func (m *mockMediaService) MarkScopedUploadComplete(ctx context.Context, uploadID, userID int64, category string, entityID int64) (*media.PendingUpload, error) {
	return nil, nil
}

func (m *mockMediaService) CancelUpload(ctx context.Context, uploadID, userID int64) error {
	return nil
}

func (m *mockMediaService) DeleteObject(ctx context.Context, key string) error {
	return nil
}

func (m *mockMediaService) GenerateObjectKey(category string, entityID int64, id string, extension string) string {
	return ""
}

func (m *mockMediaService) StartCleanupJob(ctx context.Context, interval time.Duration) {}

type mockBlocksService struct{ blocked bool }

func (m *mockBlocksService) BlockUser(ctx context.Context, blockerID, blockedID int64) error {
	return nil
}
func (m *mockBlocksService) UnblockUser(ctx context.Context, blockerID, blockedID int64) error {
	return nil
}
func (m *mockBlocksService) GetBlockedUsers(ctx context.Context, blockerID int64) ([]int64, error) {
	return nil, nil
}
func (m *mockBlocksService) CanDM(ctx context.Context, userA, userB int64) (bool, error) {
	return !m.blocked, nil
}
func (m *mockBlocksService) CheckMutualBlock(ctx context.Context, userA, userB int64) (bool, error) {
	return false, nil
}
func isForbidden(err error) bool {
	if apiErr, ok := err.(*domainErrors.APIError); ok {
		return apiErr.Status == 403
	}
	return false
}

func TestSendMessage(t *testing.T) {
	ctx := context.Background()
	guildID := int64(10)

	msgRepo := &mockMessageRepo{messages: make(map[int64]*Message)}
	chanRepo := &mockChannelRepo{channels: make(map[int64]*channels.Channel)}
	permSvc := &mockPermissionsService{channelPerms: make(map[int64]permissions.Permission)}

	svc := NewService(msgRepo, chanRepo, permSvc, &mockMediaService{}, &mockBlocksService{}, nil, nil, nil)

	// Setup Guild Channel
	channelID := int64(100)
	chanRepo.channels[channelID] = &channels.Channel{
		ID:      channelID,
		GuildID: &guildID,
		Name:    "general",
		Type:    0,
	}

	// 1. Success case: user has SEND_MESSAGES permission
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL | permissions.SEND_MESSAGES
	req := &CreateMessageRequest{Content: "Hello world!"}
	resp, err := svc.SendMessage(ctx, channelID, 1, req)
	if err != nil {
		t.Fatalf("expected SendMessage success, got: %v", err)
	}
	if resp.Content != "Hello world!" {
		t.Errorf("expected content 'Hello world!', got: %s", resp.Content)
	}
	if len(msgRepo.outboxEvents) != 1 {
		t.Fatalf("expected 1 outbox event to be created, got: %d", len(msgRepo.outboxEvents))
	}
	event := msgRepo.outboxEvents[0]
	if event.EventType != MessageCreatedEvent {
		t.Errorf("expected outbox event type %s, got: %s", MessageCreatedEvent, event.EventType)
	}

	// 2. Permission Denied case
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL // missing SEND_MESSAGES
	_, err = svc.SendMessage(ctx, channelID, 1, req)
	if !isForbidden(err) {
		t.Errorf("expected ErrForbidden status 403, got: %v", err)
	}

	// 3. Validation Empty Content
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL | permissions.SEND_MESSAGES
	_, err = svc.SendMessage(ctx, channelID, 1, &CreateMessageRequest{Content: ""})
	if err == nil {
		t.Errorf("expected error for empty content, got nil")
	}

	// 4. Validation Too Long Content
	tooLongContent := make([]byte, 2001)
	for i := range tooLongContent {
		tooLongContent[i] = 'a'
	}
	_, err = svc.SendMessage(ctx, channelID, 1, &CreateMessageRequest{Content: string(tooLongContent)})
	if !errors.Is(err, ErrContentTooLong) {
		t.Errorf("expected ErrContentTooLong, got: %v", err)
	}

	// 5. Valid Reply Target
	permSvc.channelPerms[channelID] |= permissions.READ_MESSAGE_HISTORY
	parentID := int64(999)
	msgRepo.messages[parentID] = &Message{ID: parentID, ChannelID: channelID, Content: "parent"}
	resp, err = svc.SendMessage(ctx, channelID, 1, &CreateMessageRequest{Content: "reply", ReplyToMessageID: &parentID})
	if err != nil {
		t.Fatalf("expected reply SendMessage success, got: %v", err)
	}
	if *resp.ReplyToMessageID != parentID {
		t.Errorf("expected reply target message ID %d, got: %d", parentID, *resp.ReplyToMessageID)
	}

	// 6. Invalid Reply Target: Missing
	missingParentID := int64(888)
	_, err = svc.SendMessage(ctx, channelID, 1, &CreateMessageRequest{Content: "reply", ReplyToMessageID: &missingParentID})
	if !errors.Is(err, ErrReplyTargetNotFound) {
		t.Errorf("expected ErrReplyTargetNotFound, got: %v", err)
	}

	// 7. Invalid Reply Target: Channel Mismatch
	otherChannelID := int64(200)
	chanRepo.channels[otherChannelID] = &channels.Channel{ID: otherChannelID, GuildID: &guildID, Name: "other", Type: 0}
	permSvc.channelPerms[otherChannelID] = permissions.VIEW_CHANNEL | permissions.SEND_MESSAGES
	otherMsgID := int64(777)
	msgRepo.messages[otherMsgID] = &Message{ID: otherMsgID, ChannelID: otherChannelID, Content: "other channel parent"}
	_, err = svc.SendMessage(ctx, channelID, 1, &CreateMessageRequest{Content: "reply", ReplyToMessageID: &otherMsgID})
	if !errors.Is(err, ErrReplyTargetNotFound) {
		t.Errorf("expected ErrReplyTargetNotFound, got: %v", err)
	}

	// 8. Transaction Rollback
	msgRepo.createErr = errors.New("database insert error")
	_, err = svc.SendMessage(ctx, channelID, 1, req)
	if err == nil || err.Error() != "database insert error" {
		t.Errorf("expected database insert error, got: %v", err)
	}
}

func TestDMChannelAuthorization(t *testing.T) {
	ctx := context.Background()

	msgRepo := &mockMessageRepo{messages: make(map[int64]*Message)}
	chanRepo := &mockChannelRepo{channels: make(map[int64]*channels.Channel)}
	permSvc := &mockPermissionsService{}

	svc := NewService(msgRepo, chanRepo, permSvc, &mockMediaService{}, &mockBlocksService{}, nil, nil, nil)

	dmChannelID := int64(500)
	chanRepo.channels[dmChannelID] = &channels.Channel{
		ID:      dmChannelID,
		GuildID: nil, // DM channel
		Name:    "direct",
		Type:    3,
	}

	// 1. Participant Access (Allowed)
	msgRepo.isDMParticipant = true
	req := &CreateMessageRequest{Content: "DM Hello"}
	resp, err := svc.SendMessage(ctx, dmChannelID, 1, req)
	if err != nil {
		t.Fatalf("expected DM SendMessage success, got: %v", err)
	}
	if resp.Content != "DM Hello" {
		t.Errorf("expected content 'DM Hello', got: %s", resp.Content)
	}

	// 2. Non-Participant Access (Denied)
	msgRepo.isDMParticipant = false
	_, err = svc.SendMessage(ctx, dmChannelID, 999, req)
	if !isForbidden(err) {
		t.Errorf("expected ErrForbidden status 403, got: %v", err)
	}
}

func TestSyncReadState(t *testing.T) {
	ctx := context.Background()
	guildID := int64(10)

	msgRepo := &mockMessageRepo{}
	chanRepo := &mockChannelRepo{channels: make(map[int64]*channels.Channel)}
	permSvc := &mockPermissionsService{channelPerms: make(map[int64]permissions.Permission)}

	svc := NewService(msgRepo, chanRepo, permSvc, &mockMediaService{}, &mockBlocksService{}, nil, nil, nil)

	channelID := int64(100)
	chanRepo.channels[channelID] = &channels.Channel{ID: channelID, GuildID: &guildID}

	// Case 1: Member has access
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL
	err := svc.SyncReadState(ctx, channelID, 1, 12345)
	if err != nil {
		t.Fatalf("expected SyncReadState success, got: %v", err)
	}

	// Case 2: Member has no access
	permSvc.channelPerms[channelID] = 0 // missing VIEW_CHANNEL
	err = svc.SyncReadState(ctx, channelID, 1, 12345)
	if !isForbidden(err) {
		t.Errorf("expected ErrForbidden, got: %v", err)
	}
}

func TestEditMessage(t *testing.T) {
	ctx := context.Background()
	guildID := int64(10)

	msgRepo := &mockMessageRepo{messages: make(map[int64]*Message)}
	chanRepo := &mockChannelRepo{channels: make(map[int64]*channels.Channel)}
	permSvc := &mockPermissionsService{channelPerms: make(map[int64]permissions.Permission)}

	svc := NewService(msgRepo, chanRepo, permSvc, &mockMediaService{}, &mockBlocksService{}, nil, nil, nil)

	channelID := int64(100)
	chanRepo.channels[channelID] = &channels.Channel{ID: channelID, GuildID: &guildID}
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL | permissions.SEND_MESSAGES

	msgID := int64(55)
	msgRepo.messages[msgID] = &Message{ID: msgID, ChannelID: channelID, AuthorID: 1, Content: "old content"}

	// Case 1: Author edits own message
	resp, err := svc.EditMessage(ctx, channelID, msgID, 1, &UpdateMessageRequest{Content: "new content"})
	if err != nil {
		t.Fatalf("expected EditMessage success, got: %v", err)
	}
	if resp.Content != "new content" {
		t.Errorf("expected updated content 'new content', got: %s", resp.Content)
	}

	// Case 2: Edit other user's message (Denied)
	_, err = svc.EditMessage(ctx, channelID, msgID, 999, &UpdateMessageRequest{Content: "hacked"})
	if !isForbidden(err) {
		t.Errorf("expected ErrForbidden, got: %v", err)
	}
}

func TestDeleteMessage(t *testing.T) {
	ctx := context.Background()
	guildID := int64(10)

	msgRepo := &mockMessageRepo{messages: make(map[int64]*Message)}
	chanRepo := &mockChannelRepo{channels: make(map[int64]*channels.Channel)}
	permSvc := &mockPermissionsService{channelPerms: make(map[int64]permissions.Permission)}

	svc := NewService(msgRepo, chanRepo, permSvc, &mockMediaService{}, &mockBlocksService{}, nil, nil, nil)

	channelID := int64(100)
	chanRepo.channels[channelID] = &channels.Channel{ID: channelID, GuildID: &guildID}
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL

	msgID := int64(55)

	// Case 1: Author deletes own message (Allowed)
	msgRepo.messages[msgID] = &Message{ID: msgID, ChannelID: channelID, AuthorID: 1, Content: "delete me"}
	err := svc.DeleteMessage(ctx, channelID, msgID, 1)
	if err != nil {
		t.Fatalf("expected successful deletion by author, got: %v", err)
	}

	// Case 2: Non-author deletes message without MANAGE_MESSAGES permission (Denied)
	msgRepo.messages[msgID] = &Message{ID: msgID, ChannelID: channelID, AuthorID: 1, Content: "delete me"}
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL // missing MANAGE_MESSAGES
	err = svc.DeleteMessage(ctx, channelID, msgID, 999)
	if !isForbidden(err) {
		t.Errorf("expected ErrForbidden, got: %v", err)
	}

	// Case 3: Non-author deletes message WITH MANAGE_MESSAGES permission (Allowed)
	msgRepo.messages[msgID] = &Message{ID: msgID, ChannelID: channelID, AuthorID: 1, Content: "delete me"}
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL | permissions.MANAGE_MESSAGES
	err = svc.DeleteMessage(ctx, channelID, msgID, 999)
	if err != nil {
		t.Fatalf("expected successful deletion via MANAGE_MESSAGES, got: %v", err)
	}

	// Case 4: Non-author deletes message in DM channel (Always Denied)
	dmChannelID := int64(500)
	chanRepo.channels[dmChannelID] = &channels.Channel{ID: dmChannelID, GuildID: nil, Type: 3}
	msgRepo.isDMParticipant = true
	dmMsgID := int64(66)
	msgRepo.messages[dmMsgID] = &Message{ID: dmMsgID, ChannelID: dmChannelID, AuthorID: 1, Content: "DM message"}

	err = svc.DeleteMessage(ctx, dmChannelID, dmMsgID, 2)
	if !isForbidden(err) {
		t.Errorf("expected ErrForbidden deleting another user's DM message, got: %v", err)
	}
}

func TestGetMessages(t *testing.T) {
	ctx := context.Background()
	guildID := int64(10)

	msgRepo := &mockMessageRepo{messages: make(map[int64]*Message)}
	chanRepo := &mockChannelRepo{channels: make(map[int64]*channels.Channel)}
	permSvc := &mockPermissionsService{channelPerms: make(map[int64]permissions.Permission)}

	svc := NewService(msgRepo, chanRepo, permSvc, &mockMediaService{}, &mockBlocksService{}, nil, nil, nil)

	channelID := int64(100)
	chanRepo.channels[channelID] = &channels.Channel{
		ID:      channelID,
		GuildID: &guildID,
		Name:    "general",
		Type:    0,
	}

	// 1. Success case: user has VIEW_CHANNEL and READ_MESSAGE_HISTORY permissions
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL | permissions.READ_MESSAGE_HISTORY
	msgRepo.listMessages = []MessageResponse{
		{ID: 101, ChannelID: channelID, Content: "Hello world!"},
		{ID: 102, ChannelID: channelID, Content: "", Deleted: true}, // Tombstone
	}

	res, err := svc.GetMessages(ctx, channelID, 1, 0, 10)
	if err != nil {
		t.Fatalf("expected successful GetMessages, got: %v", err)
	}
	if len(res) != 2 {
		t.Errorf("expected 2 messages, got: %d", len(res))
	}
	if res[0].Content != "Hello world!" {
		t.Errorf("expected msg content, got: %s", res[0].Content)
	}
	if !res[1].Deleted {
		t.Errorf("expected second message to be deleted")
	}

	// 2. Permission Denied case (missing READ_MESSAGE_HISTORY)
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL
	_, err = svc.GetMessages(ctx, channelID, 1, 0, 10)
	if !isForbidden(err) {
		t.Errorf("expected ErrForbidden status 403, got: %v", err)
	}

	// 3. Limit normalization
	permSvc.channelPerms[channelID] = permissions.VIEW_CHANNEL | permissions.READ_MESSAGE_HISTORY
	// Test limit clamp
	_, err = svc.GetMessages(ctx, channelID, 1, 0, -5)
	if err != nil {
		t.Fatalf("expected limit normalization success, got: %v", err)
	}
}

func TestMessageAndAttachmentAuthorization(t *testing.T) {
	ctx := context.Background()
	guild := int64(1)
	channelsRepo := &mockChannelRepo{channels: map[int64]*channels.Channel{
		10: {ID: 10, GuildID: &guild, Type: 0}, 11: {ID: 11, GuildID: &guild, Type: 1}, 12: {ID: 12, GuildID: &guild, Type: 2}, 13: {ID: 13, Type: 3},
	}}
	repo := &mockMessageRepo{messages: map[int64]*Message{55: {ID: 55, ChannelID: 10, AuthorID: 1, Content: "secret"}}, attachment: &Attachment{ID: 77, StorageKey: "attachments/10/11111111-1111-1111-1111-111111111111.png"}, attachmentChannelID: 10, isDMParticipant: true}
	perms := &mockPermissionsService{channelPerms: map[int64]permissions.Permission{}}
	storage := &mockMediaService{}
	blocks := &mockBlocksService{}
	svc := NewService(repo, channelsRepo, perms, storage, blocks, nil, nil, nil)
	upload := &media.UploadRequest{}
	text := &CreateMessageRequest{Content: "hello"}
	withAttachment := &CreateMessageRequest{AttachmentUploadIDs: []string{"99"}}
	perms.channelPerms[10] = permissions.SEND_MESSAGES | permissions.ATTACH_FILES | permissions.MANAGE_MESSAGES | permissions.READ_MESSAGE_HISTORY
	if _, err := svc.SendMessage(ctx, 10, 1, text); !isForbidden(err) {
		t.Fatalf("hidden send: %v", err)
	}
	if _, err := svc.GenerateAttachmentUploadURL(ctx, 10, 1, upload); !isForbidden(err) {
		t.Fatalf("hidden upload: %v", err)
	}
	if _, err := svc.EditMessage(ctx, 10, 55, 1, &UpdateMessageRequest{Content: "changed"}); !isForbidden(err) {
		t.Fatalf("hidden edit: %v", err)
	}
	if err := svc.DeleteMessage(ctx, 10, 55, 1); !isForbidden(err) {
		t.Fatalf("hidden delete: %v", err)
	}
	if _, err := svc.GetAttachmentDownloadURL(ctx, 10, 77, 1); !isForbidden(err) {
		t.Fatalf("hidden download: %v", err)
	}
	if repo.messageReads != 0 || repo.attachmentReads != 0 || storage.uploads != 0 || storage.downloads != 0 || len(repo.outboxEvents) != 0 {
		t.Fatal("denied request accessed or modified message resources")
	}
	perms.channelPerms[10] = permissions.VIEW_CHANNEL | permissions.SEND_MESSAGES
	if _, err := svc.SendMessage(ctx, 10, 1, withAttachment); !isForbidden(err) {
		t.Fatalf("send attachment without permission: %v", err)
	}
	if _, err := svc.GenerateAttachmentUploadURL(ctx, 10, 1, upload); !isForbidden(err) {
		t.Fatalf("upload without attach permission: %v", err)
	}
	if _, err := svc.GetAttachmentDownloadURL(ctx, 10, 77, 1); !isForbidden(err) {
		t.Fatalf("download without history permission: %v", err)
	}
	parent := int64(55)
	if _, err := svc.SendMessage(ctx, 10, 1, &CreateMessageRequest{Content: "reply", ReplyToMessageID: &parent}); !isForbidden(err) {
		t.Fatalf("reply without history permission: %v", err)
	}
	perms.channelPerms[10] = permissions.VIEW_CHANNEL | permissions.SEND_MESSAGES | permissions.ATTACH_FILES | permissions.READ_MESSAGE_HISTORY
	if _, err := svc.SendMessage(ctx, 10, 1, withAttachment); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GenerateAttachmentUploadURL(ctx, 10, 1, upload); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetAttachmentDownloadURL(ctx, 10, 77, 1); err != nil {
		t.Fatal(err)
	}
	repo.attachment.StorageKey = "attachments/11/11111111-1111-1111-1111-111111111111.png"
	if _, err := svc.GetAttachmentDownloadURL(ctx, 10, 77, 1); err == nil {
		t.Fatal("legacy cross-channel attachment authorized")
	}
	if storage.downloads != 1 {
		t.Fatal("invalid attachment received a download URL")
	}
	perms.channelPerms[10] = permissions.VIEW_CHANNEL
	if _, err := svc.EditMessage(ctx, 10, 55, 1, &UpdateMessageRequest{Content: "changed"}); !isForbidden(err) {
		t.Fatalf("edit without send permission: %v", err)
	}
	perms.channelPerms[11] = permissions.ADMINISTRATOR
	if _, err := svc.SendMessage(ctx, 11, 1, text); err != nil {
		t.Fatalf("voice chat unavailable: %v", err)
	}
	perms.channelPerms[12] = permissions.ADMINISTRATOR
	if _, err := svc.SendMessage(ctx, 12, 1, text); err == nil {
		t.Fatal("category accepted a message")
	}
	blocks.blocked = true
	if _, err := svc.GenerateAttachmentUploadURL(ctx, 13, 1, upload); !isForbidden(err) {
		t.Fatalf("blocked dm upload: %v", err)
	}
}
