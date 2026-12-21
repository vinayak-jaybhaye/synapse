package media

import (
	"context"
	"fmt"
	"log/slog"
	"mime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gabriel-vasile/mimetype"
	"github.com/google/uuid"
	"github.com/synapse/api/internal/errors"
	"github.com/synapse/api/internal/snowflake"
)

// Service defines the interface for media business logic
type Service interface {
	GenerateUploadURL(ctx context.Context, userID int64, entityID int64, req *UploadRequest) (*UploadResponse, error)
	GenerateDownloadURL(ctx context.Context, key string, expires time.Duration) (*DownloadResponse, error)
	GenerateObjectKey(category string, entityID int64, id string, extension string) string

	MarkUploadComplete(ctx context.Context, uploadID, userID int64) (*PendingUpload, error)
	MarkScopedUploadComplete(ctx context.Context, uploadID, userID int64, category string, entityID int64) (*PendingUpload, error)
	CancelUpload(ctx context.Context, uploadID, userID int64) error
	DeleteObject(ctx context.Context, key string) error
	StartCleanupJob(ctx context.Context, interval time.Duration)
}

type service struct {
	storage Storage
	repo    Repository
}

// NewService creates a new media service instance
func NewService(storage Storage, repo Repository) Service {
	return &service{
		storage: storage,
		repo:    repo,
	}
}

func (s *service) GenerateUploadURL(ctx context.Context, userID int64, entityID int64, req *UploadRequest) (*UploadResponse, error) {
	// 1. Validate Category
	policy, exists := Policies[req.Category]
	if !exists {
		return nil, ErrInvalidCategory
	}

	if !utf8.ValidString(req.FileName) || req.FileName == "" || utf8.RuneCountInString(req.FileName) > 255 {
		return nil, errors.NewBadRequest("invalid file name length")
	}
	if entityID <= 0 || !safeExtension.MatchString(req.Extension) {
		return nil, errors.NewBadRequest("invalid upload scope or file extension")
	}

	// 2. Validate Size
	if req.Size <= 0 {
		return nil, errors.NewBadRequest("file size must be positive")
	}
	if req.Size > policy.MaxSize {
		return nil, ErrFileTooLarge
	}

	// 3. Validate MIME Type
	isValidMime := false
	for _, mime := range policy.AllowedMimes {
		if req.ContentType == mime {
			isValidMime = true
			break
		}
	}
	if !isValidMime {
		return nil, ErrInvalidMimeType
	}

	// 4. Generate Object Key
	id := uuid.New().String()
	objectKey := s.GenerateObjectKey(req.Category, entityID, id, req.Extension)

	// 5. Upload into a private namespace. The final media key is only written
	// by the server after the file has been verified.
	uploadKey := "pending-uploads/" + objectKey
	expires := 15 * time.Minute
	uploadURL, err := s.storage.PresignPut(ctx, uploadKey, req.ContentType, req.Size, expires)
	if err != nil {
		return nil, err
	}

	// 6. Create Pending Upload Record
	uploadID := snowflake.GenerateID()
	expiresAt := time.Now().Add(expires)

	pending := &PendingUpload{
		ID:        uploadID,
		UserID:    userID,
		ObjectKey: objectKey,
		UploadKey: uploadKey,
		Category:  req.Category,
		FileName:  req.FileName,
		MimeType:  req.ContentType,
		FileSize:  req.Size,
		Status:    StatusRequested,
		CreatedAt: time.Now(),
		ExpiresAt: &expiresAt,
	}

	if err := s.repo.CreatePendingUpload(ctx, pending); err != nil {
		return nil, fmt.Errorf("failed to save pending upload: %w", err)
	}

	return &UploadResponse{
		UploadID:  uploadID,
		UploadURL: uploadURL,
		ObjectKey: objectKey,
		ExpiresIn: int(expires.Seconds()),
	}, nil
}

func (s *service) GenerateDownloadURL(ctx context.Context, key string, expires time.Duration) (*DownloadResponse, error) {
	if expires == 0 {
		expires = 15 * time.Minute
	}

	downloadURL, err := s.storage.PresignGet(ctx, key, expires)
	if err != nil {
		return nil, err
	}

	return &DownloadResponse{
		DownloadURL: downloadURL,
		ExpiresIn:   int(expires.Seconds()),
	}, nil
}

func (s *service) GenerateObjectKey(category string, entityID int64, id string, extension string) string {
	policy, exists := Policies[category]
	prefix := ""
	if exists {
		prefix = fmt.Sprintf(policy.Prefix, entityID)
	} else {
		prefix = fmt.Sprintf("%s/%d/", category, entityID)
	}
	return fmt.Sprintf("%s%s%s", prefix, id, extension)
}

func (s *service) MarkUploadComplete(ctx context.Context, uploadID, userID int64) (*PendingUpload, error) {
	return s.completeUpload(ctx, uploadID, userID, "", 0)
}

// MarkScopedUploadComplete checks the category and entity before allowing a
// profile or guild update to use the upload.
func (s *service) MarkScopedUploadComplete(ctx context.Context, uploadID, userID int64, category string, entityID int64) (*PendingUpload, error) {
	if ObjectKeyPattern(category, entityID) == "" {
		return nil, errors.NewBadRequest("invalid upload scope")
	}
	return s.completeUpload(ctx, uploadID, userID, category, entityID)
}

func (s *service) completeUpload(ctx context.Context, uploadID, userID int64, category string, entityID int64) (*PendingUpload, error) {
	// Bound the storage operations performed while the pending upload is locked.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	upload, err := s.repo.CompletePendingUpload(ctx, uploadID, userID, func(upload *PendingUpload) error {
		if category != "" && (upload.Category != category || !ObjectKeyMatchesScope(category, entityID, upload.ObjectKey)) {
			return errors.NewBadRequest("upload does not match the requested media scope")
		}
		if upload.ExpiresAt == nil || !upload.ExpiresAt.After(time.Now()) {
			return errors.NewBadRequest("upload has expired")
		}
		if upload.Status != StatusRequested && upload.Status != StatusUploading && upload.Status != StatusUploaded {
			return errors.NewBadRequest("upload is not in a valid state to be completed")
		}
		return s.verifyUpload(ctx, upload)
	})
	if err != nil {
		return nil, err
	}
	if upload == nil {
		return nil, errors.NewNotFound("upload not found")
	}
	return upload, nil
}

func (s *service) verifyUpload(ctx context.Context, upload *PendingUpload) error {
	policy, ok := Policies[upload.Category]
	if !ok {
		return ErrInvalidCategory
	}
	parts := strings.SplitN(upload.ObjectKey, "/", 3)
	if len(parts) != 3 {
		return errors.NewBadRequest("invalid upload scope")
	}
	entityID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || !ObjectKeyMatchesScope(upload.Category, entityID, upload.ObjectKey) || upload.UploadKey == "" || upload.UploadKey == upload.ObjectKey {
		return errors.NewBadRequest("invalid upload scope")
	}
	if upload.UploadKey != "pending-uploads/"+upload.ObjectKey && !ObjectKeyMatchesScope(upload.Category, entityID, upload.UploadKey) {
		return errors.NewBadRequest("invalid upload source")
	}
	// A repeated completion verifies the immutable destination, without copying a
	// staging object that the original PUT URL may since have replaced.
	source := upload.UploadKey
	alreadyVerified := upload.VerifiedAt != nil && upload.Status == StatusUploaded
	if alreadyVerified {
		source = upload.ObjectKey
	}
	metadata, err := s.storage.HeadObject(ctx, source)
	if err != nil {
		return err
	}
	if metadata.Size > policy.MaxSize {
		return ErrFileTooLarge
	}
	if metadata.Size <= 0 || metadata.Size != upload.FileSize {
		return ErrUploadSizeMismatch
	}
	declared, _, err := mime.ParseMediaType(upload.MimeType)
	if err != nil || !mimetype.EqualsAny(declared, policy.AllowedMimes...) {
		return ErrInvalidMimeType
	}
	actual, _, err := mime.ParseMediaType(metadata.ContentType)
	if err != nil || actual != declared {
		return ErrUploadContentTypeMismatch
	}
	const signatureBytes = 3072
	prefix, err := s.storage.ReadObjectPrefix(ctx, source, metadata.ETag, min(metadata.Size, signatureBytes))
	if err != nil {
		return err
	}
	if !matchesMediaSignature(declared, prefix) {
		return ErrUploadContentTypeMismatch
	}
	if alreadyVerified {
		return nil
	}
	return s.storage.CopyVerifiedObject(ctx, source, upload.ObjectKey, metadata.ETag, declared)
}

// A plain-text file can contain structured text or source code. APNG and M4V
// are compatible variants of the PNG and MP4 containers respectively.
func matchesMediaSignature(declared string, prefix []byte) bool {
	detected := mimetype.Detect(prefix)
	if detected.Is(declared) {
		return true
	}
	switch declared {
	case "text/plain":
		if detected.Is("text/html") || detected.Is("image/svg+xml") || detected.Is("text/xml") || detected.Is("application/xml") {
			return false
		}
		for parent := detected.Parent(); parent != nil; parent = parent.Parent() {
			if parent.Is("text/plain") {
				return true
			}
		}
	case "image/png":
		return detected.Is("image/vnd.mozilla.apng")
	case "video/mp4":
		return detected.Is("video/x-m4v")
	}
	return false
}

func (s *service) CancelUpload(ctx context.Context, uploadID, userID int64) error {
	upload, err := s.repo.GetPendingUpload(ctx, uploadID)
	if err != nil {
		return err
	}
	if upload == nil || upload.UserID != userID {
		return errors.NewNotFound("upload not found")
	}
	// Claim cancellation in PostgreSQL before deleting the object, so a concurrent
	// message transaction cannot consume an object that is about to be removed.
	cancelled, err := s.repo.CancelPendingUpload(ctx, uploadID, userID)
	if err != nil {
		return err
	}
	if !cancelled {
		return errors.NewConflict("upload is no longer available")
	}
	// The temporary object remains private until cleanup. Retaining it prevents
	// a create-only PUT URL from being reused after cancellation. Remove any
	// final object immediately; legacy staging keys may already be public.
	if strings.HasPrefix(upload.UploadKey, "pending-uploads/") {
		return s.storage.Delete(ctx, upload.ObjectKey)
	}
	return s.deleteUploadObjects(ctx, upload)
}

func (s *service) deleteUploadObjects(ctx context.Context, u *PendingUpload) error {
	if u.UploadKey != "" && u.UploadKey != u.ObjectKey {
		if err := s.storage.Delete(ctx, u.UploadKey); err != nil {
			return err
		}
	}
	if u.Status != StatusConsumed {
		return s.storage.Delete(ctx, u.ObjectKey)
	}
	return nil
}

func (s *service) DeleteObject(ctx context.Context, key string) error {
	err := s.storage.Delete(ctx, key)
	if err != nil {
		// If S3 deletion failed, mark the database record as EXPIRED so the cleanup job can retry it later
		_ = s.repo.UpdateStatusByKey(ctx, key, StatusExpired, time.Now())
		return err
	}
	// Keep any pending record until its staging upload URL has expired.
	return nil
}

// StartCleanupJob starts a background job that cleans up expired uploads
func (s *service) StartCleanupJob(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		for {
			select {
			case <-ctx.Done():
				ticker.Stop()
				return
			case <-ticker.C:
				s.cleanupExpiredUploads(ctx)
			}
		}
	}()
}

// cleanupExpiredUploads deletes expired uploads from S3 and the database
func (s *service) cleanupExpiredUploads(ctx context.Context) {
	uploads, err := s.repo.GetExpiredUploads(ctx)
	if err != nil {
		slog.Error("Cleanup job failed to get expired uploads", "err", err)
		return
	}

	for _, u := range uploads {
		if err := s.deleteUploadObjects(ctx, &u); err != nil {
			slog.Error("Cleanup job failed to delete upload objects", "upload_id", u.ID, "err", err)
			continue
		}
		_ = s.repo.DeletePendingUpload(ctx, u.ID)
	}
}
