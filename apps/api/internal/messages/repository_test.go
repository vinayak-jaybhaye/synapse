package messages

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	apierrors "github.com/synapse/api/internal/errors"
	"github.com/synapse/api/internal/guilds"
	"github.com/synapse/api/internal/media"
	"github.com/synapse/api/internal/users"
)

// Exercises the actual PostgreSQL consumption transaction using an isolated schema.
func TestPostgresAttachmentAuthorization(t *testing.T) {
	dsn := os.Getenv("TEST_MESSAGE_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_MESSAGE_POSTGRES_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("message_auth_%d", time.Now().UnixNano())
	if _, err := db.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	if _, err := db.ExecContext(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"001_initial_schema.sql", "004_outbox_partitioning.sql"} {
		migration, err := os.ReadFile("../../migrations/" + file)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(migration), "-- +goose Down")
		if _, err = db.ExecContext(ctx, up); err != nil {
			t.Fatalf("apply %s: %v", file, err)
		}
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO users(id,username,email,password_hash) VALUES (1,'one','one@example.invalid','test'),(2,'two','two@example.invalid','test'); INSERT INTO guilds(id,owner_id,name) VALUES(1,1,'test'); INSERT INTO channels(id,guild_id,name,type,position) VALUES(10,1,'visible',0,0),(11,1,'private',0,1)`); err != nil {
		t.Fatal(err)
	}
	validKey := "attachments/10/11111111-1111-1111-1111-111111111111.png"
	// Exercise the upgrade with a pre-existing upload that was marked complete by the old API.
	if _, err := db.ExecContext(ctx, `INSERT INTO pending_uploads(id,user_id,object_key,category,file_name,mime_type,file_size,status,expires_at) VALUES(900,1,$1,'attachment','old.png','image/png',10,'UPLOADED',clock_timestamp()+interval '15 minutes')`, validKey); err != nil {
		t.Fatal(err)
	}
	legacyAvatarKey := "avatars/1/22222222-2222-2222-2222-222222222222.png"
	if _, err := db.ExecContext(ctx, `UPDATE users SET avatar_key=$1 WHERE id=1`, legacyAvatarKey); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO pending_uploads(id,user_id,object_key,category,file_name,mime_type,file_size,status,expires_at) VALUES(901,1,$1,'avatar','saved.png','image/png',10,'UPLOADED',clock_timestamp()-interval '1 minute')`, legacyAvatarKey); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/009_verify_media_uploads.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(migration), "-- +goose Down")
	if _, err = db.ExecContext(ctx, up); err != nil {
		t.Fatal(err)
	}
	repo := NewPGRepository(db)
	mediaRepo := media.NewPGRepository(db)
	legacy, err := mediaRepo.GetPendingUpload(ctx, 900)
	if err != nil || legacy == nil || legacy.UploadKey != validKey || legacy.ObjectKey == validKey || legacy.VerifiedAt != nil || legacy.Status != media.StatusRequested || !media.ObjectKeyMatchesScope(media.CategoryAttachment, 10, legacy.ObjectKey) {
		t.Fatalf("legacy upload was not safely migrated: %v, %v", legacy, err)
	}
	saved, err := mediaRepo.GetPendingUpload(ctx, 901)
	if err != nil || saved == nil || saved.Status != media.StatusConsumed || saved.ObjectKey != legacyAvatarKey || saved.UploadKey != "" {
		t.Fatalf("migration did not protect referenced media: %v, %v", saved, err)
	}
	if _, err := repo.CreateMessageWithAttachments(ctx, &Message{ID: 499, ChannelID: 10, AuthorID: 1, Content: "unverified", CreatedAt: time.Now()}, []int64{900}); err != ErrInvalidAttachmentUpload {
		t.Fatalf("unverified legacy upload consumed: %v", err)
	}
	future := time.Now().Add(time.Minute)
	past := time.Now().Add(-time.Minute)
	for _, tc := range []struct {
		name          string
		owner         int64
		category, key string
		status        media.UploadStatus
		expires       *time.Time
	}{
		{"foreign owner", 2, media.CategoryAttachment, validKey, media.StatusUploaded, &future},
		{"other category", 1, media.CategoryAvatar, validKey, media.StatusUploaded, &future},
		{"other channel", 1, media.CategoryAttachment, "attachments/11/11111111-1111-1111-1111-111111111111.png", media.StatusUploaded, &future},
		{"prefix collision", 1, media.CategoryAttachment, "attachments/101/11111111-1111-1111-1111-111111111111.png", media.StatusUploaded, &future},
		{"unsafe key", 1, media.CategoryAttachment, validKey + "/../test", media.StatusUploaded, &future},
		{"backslash", 1, media.CategoryAttachment, validKey + "\\test", media.StatusUploaded, &future},
		{"expired", 1, media.CategoryAttachment, validKey, media.StatusUploaded, &past},
		{"missing expiry", 1, media.CategoryAttachment, validKey, media.StatusUploaded, nil},
		{"incomplete", 1, media.CategoryAttachment, validKey, media.StatusRequested, &future},
		{"cancelled", 1, media.CategoryAttachment, validKey, media.StatusCancelled, &future},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.ExecContext(ctx, "DELETE FROM pending_uploads"); err != nil {
				t.Fatal(err)
			}
			if err := mediaRepo.CreatePendingUpload(ctx, &media.PendingUpload{ID: 100, UserID: 1, ObjectKey: validKey, Category: media.CategoryAttachment, FileName: "valid.png", MimeType: "image/png", FileSize: 10, Status: media.StatusUploaded, CreatedAt: time.Now(), ExpiresAt: &future, UploadKey: "pending-uploads/" + validKey, VerifiedAt: &future}); err != nil {
				t.Fatal(err)
			}
			if err := mediaRepo.CreatePendingUpload(ctx, &media.PendingUpload{ID: 101, UserID: tc.owner, ObjectKey: tc.key, Category: tc.category, FileName: "invalid.png", MimeType: "image/png", FileSize: 10, Status: tc.status, CreatedAt: time.Now(), ExpiresAt: tc.expires, VerifiedAt: &future}); err != nil {
				t.Fatal(err)
			}
			if _, err := repo.CreateMessageWithAttachments(ctx, &Message{ID: 500, ChannelID: 10, AuthorID: 1, Content: "mixed", CreatedAt: time.Now()}, []int64{100, 101}); err != ErrInvalidAttachmentUpload {
				t.Fatalf("expected rejected upload, got %v", err)
			}
			var pending, messages, attachments, outbox int
			if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM pending_uploads),(SELECT count(*) FROM messages),(SELECT count(*) FROM message_attachments),(SELECT count(*) FROM outbox_events)`).Scan(&pending, &messages, &attachments, &outbox); err != nil {
				t.Fatal(err)
			}
			if pending != 2 || messages != 0 || attachments != 0 || outbox != 0 {
				t.Fatalf("transaction failed to roll back: %d %d %d %d", pending, messages, attachments, outbox)
			}
		})
	}
	if err := mediaRepo.CreatePendingUpload(ctx, &media.PendingUpload{ID: 103, UserID: 1, ObjectKey: validKey, UploadKey: "pending-uploads/" + validKey, Category: media.CategoryAttachment, FileName: "unverified.png", MimeType: "image/png", FileSize: 10, Status: media.StatusUploaded, CreatedAt: time.Now(), ExpiresAt: &future}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateMessageWithAttachments(ctx, &Message{ID: 504, ChannelID: 10, AuthorID: 1, Content: "unverified", CreatedAt: time.Now()}, []int64{103}); err != ErrInvalidAttachmentUpload {
		t.Fatalf("unverified completed row consumed: %v", err)
	}
	// Valid upload is consumed once, and only its channel can retrieve it.
	resp, err := repo.CreateMessageWithAttachments(ctx, &Message{ID: 501, ChannelID: 10, AuthorID: 1, Content: "valid", CreatedAt: time.Now()}, []int64{100})
	if err != nil || len(resp.Attachments) != 1 {
		t.Fatalf("valid attachment failed: %v", err)
	}
	if cancelled, err := mediaRepo.CancelPendingUpload(ctx, 100, 1); err != nil || cancelled {
		t.Fatalf("consumed upload was cancelled: %v", err)
	}
	if _, err := repo.CreateMessageWithAttachments(ctx, &Message{ID: 502, ChannelID: 10, AuthorID: 1, Content: "reuse", CreatedAt: time.Now()}, []int64{100}); err != ErrInvalidAttachmentUpload {
		t.Fatalf("consumed upload reused: %v", err)
	}
	id := resp.Attachments[0].ID
	if a, err := repo.GetAttachment(ctx, 11, id); err != nil || a != nil {
		t.Fatalf("wrong channel returned attachment: %v, %v", a, err)
	}
	if a, err := repo.GetAttachment(ctx, 10, id); err != nil || a == nil {
		t.Fatalf("authorized channel lookup failed: %v", err)
	}
	// A legacy cross-channel reply or attachment must not reveal the parent or file metadata.
	if _, err := db.ExecContext(ctx, `INSERT INTO messages(id,channel_id,author_id,content) VALUES(600,11,1,'private'); INSERT INTO messages(id,channel_id,author_id,content,reply_to_message_id) VALUES(601,10,1,'visible',600); INSERT INTO message_attachments(id,message_id,storage_key,file_name,file_size,mime_type) VALUES(999,601,'attachments/11/11111111-1111-1111-1111-111111111111.png','secret.png',10,'image/png'); UPDATE messages SET deleted_at=NOW() WHERE id=501`); err != nil {
		t.Fatal(err)
	}
	list, err := repo.ListMessagesCursor(ctx, 10, 1, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if m.ID == 601 && (m.ReplyPreview != nil || m.ReplyToMessageID != nil || len(m.Attachments) != 0) {
			t.Fatal("legacy cross-channel reply leaked parent")
		}
		if m.ID == 501 && len(m.Attachments) != 0 {
			t.Fatal("deleted message exposed attachment metadata")
		}
	}
	if a, err := repo.GetAttachment(ctx, 10, id); err != nil || a != nil {
		t.Fatalf("deleted attachment was available: %v, %v", a, err)
	}

	// Completion and cancellation also enforce ownership and status in PostgreSQL.
	if err := mediaRepo.CreatePendingUpload(ctx, &media.PendingUpload{ID: 102, UserID: 1, ObjectKey: validKey, Category: media.CategoryAttachment, FileName: "cancel.png", MimeType: "image/png", FileSize: 10, Status: media.StatusRequested, CreatedAt: time.Now(), ExpiresAt: &future}); err != nil {
		t.Fatal(err)
	}
	verify := func(*media.PendingUpload) error { return nil }
	if upload, err := mediaRepo.CompletePendingUpload(ctx, 102, 2, verify); err != nil || upload != nil {
		t.Fatalf("foreign owner completed upload: %v", err)
	}
	if upload, err := mediaRepo.CompletePendingUpload(ctx, 102, 1, verify); err != nil || upload == nil || upload.VerifiedAt == nil {
		t.Fatalf("valid completion failed: %v", err)
	}
	if ok, err := mediaRepo.CancelPendingUpload(ctx, 102, 1); err != nil || !ok {
		t.Fatalf("valid cancellation failed: %v", err)
	}
	if upload, err := mediaRepo.CompletePendingUpload(ctx, 102, 1, verify); err == nil || upload != nil {
		t.Fatalf("cancelled upload was completed: %v", err)
	}
	if _, err := repo.CreateMessageWithAttachments(ctx, &Message{ID: 503, ChannelID: 10, AuthorID: 1, Content: "cancelled", CreatedAt: time.Now()}, []int64{102}); err != ErrInvalidAttachmentUpload {
		t.Fatalf("cancelled upload accepted: %v", err)
	}

	// Cleanup must retain the consumed status and staging key, so only the raw file is deleted.
	if _, err := db.ExecContext(ctx, `UPDATE pending_uploads SET expires_at=clock_timestamp()-interval '1 minute' WHERE id IN (100,102)`); err != nil {
		t.Fatal(err)
	}
	expired, err := mediaRepo.GetExpiredUploads(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var consumed, expiredCancelled bool
	for _, u := range expired {
		if u.ID == 100 {
			consumed = u.Status == media.StatusConsumed && u.UploadKey != "" && u.ObjectKey == validKey
		}
		if u.ID == 102 {
			expiredCancelled = u.Status == media.StatusExpired
		}
	}
	if !consumed || !expiredCancelled {
		t.Fatal("cleanup failed to retain consumed status or claim cancelled upload")
	}

	t.Run("settings consume uploads atomically", func(t *testing.T) {
		assertConflict := func(err error) {
			t.Helper()
			var apiErr *apierrors.APIError
			if !errors.As(err, &apiErr) || apiErr.Status != 409 {
				t.Fatalf("expected conflict, got %v", err)
			}
		}
		makeUpload := func(id int64, category, key string) *media.PendingUpload {
			t.Helper()
			now := time.Now()
			expiry := now.Add(time.Minute)
			u := &media.PendingUpload{ID: id, UserID: 1, Category: category, ObjectKey: key, UploadKey: "pending-uploads/" + key, FileName: "test.png", FileSize: 10, MimeType: "image/png", Status: media.StatusUploaded, CreatedAt: now, ExpiresAt: &expiry, VerifiedAt: &now}
			if err := mediaRepo.CreatePendingUpload(ctx, u); err != nil {
				t.Fatal(err)
			}
			return u
		}
		userRepo := users.NewPGRepository(db)
		user, err := userRepo.GetByID(ctx, 1)
		if err != nil || user == nil {
			t.Fatal(err)
		}
		staleUser := *user
		cancelled := makeUpload(201, media.CategoryAvatar, "avatars/1/22222222-2222-2222-2222-222222222223.png")
		if ok, err := mediaRepo.CancelPendingUpload(ctx, cancelled.ID, 1); err != nil || !ok {
			t.Fatalf("cancel failed: %v", err)
		}
		user.AvatarKey = &cancelled.ObjectKey
		assertConflict(userRepo.UpdateUser(ctx, user, []*media.PendingUpload{cancelled}))
		current, err := userRepo.GetByID(ctx, 1)
		if err != nil || current.AvatarKey == nil || *current.AvatarKey != legacyAvatarKey {
			t.Fatalf("failed profile update changed media reference: %v", err)
		}
		valid := makeUpload(202, media.CategoryAvatar, "avatars/1/22222222-2222-2222-2222-222222222224.png")
		current.AvatarKey = &valid.ObjectKey
		if err := userRepo.UpdateUser(ctx, current, []*media.PendingUpload{valid}); err != nil {
			t.Fatal(err)
		}
		consumed, err := mediaRepo.GetPendingUpload(ctx, valid.ID)
		if err != nil || consumed.Status != media.StatusConsumed {
			t.Fatalf("profile upload not consumed: %v", err)
		}
		assertConflict(userRepo.UpdateUser(ctx, &staleUser, nil))
		current, err = userRepo.GetByID(ctx, 1)
		if err != nil || *current.AvatarKey != valid.ObjectKey {
			t.Fatalf("stale profile update replaced verified avatar: %v", err)
		}

		guildRepo := guilds.NewPGRepository(db)
		guild, err := guildRepo.GetByID(ctx, 1)
		if err != nil || guild == nil {
			t.Fatal(err)
		}
		staleGuild := *guild
		invalidIcon := makeUpload(203, media.CategoryGuildIcon, "guild-icons/1/22222222-2222-2222-2222-222222222225.png")
		if ok, err := mediaRepo.CancelPendingUpload(ctx, invalidIcon.ID, 1); err != nil || !ok {
			t.Fatalf("cancel failed: %v", err)
		}
		guild.IconKey = &invalidIcon.ObjectKey
		assertConflict(guildRepo.UpdateGuild(ctx, guild, 1, []*media.PendingUpload{invalidIcon}, nil))
		guild, err = guildRepo.GetByID(ctx, 1)
		if err != nil || guild.IconKey != nil || guild.Version != staleGuild.Version {
			t.Fatalf("failed guild update changed row: %v", err)
		}
		icon := makeUpload(204, media.CategoryGuildIcon, "guild-icons/1/22222222-2222-2222-2222-222222222226.png")
		guild.IconKey = &icon.ObjectKey
		event := &guilds.OutboxEvent{AggregateType: "guild", AggregateID: 1, EventType: "GUILD_UPDATE"}
		if err := guildRepo.UpdateGuild(ctx, guild, 1, []*media.PendingUpload{icon}, event); err != nil {
			t.Fatal(err)
		}
		consumed, err = mediaRepo.GetPendingUpload(ctx, icon.ID)
		if err != nil || consumed.Status != media.StatusConsumed {
			t.Fatalf("icon upload not consumed: %v", err)
		}
		var payload guilds.Guild
		if err := json.Unmarshal(event.Payload, &payload); err != nil || payload.Version != staleGuild.Version+1 || payload.IconKey == nil || *payload.IconKey != icon.ObjectKey {
			t.Fatalf("guild event does not match committed update: %v", err)
		}
		assertConflict(guildRepo.UpdateGuild(ctx, &staleGuild, 1, nil, nil))
	})
}
