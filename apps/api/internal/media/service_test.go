package media

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	apierrors "github.com/synapse/api/internal/errors"
)

type uploadRepository struct {
	Repository
	upload                        *PendingUpload
	completed, cancelled, deleted int
	available                     bool
}

func (r *uploadRepository) CreatePendingUpload(_ context.Context, upload *PendingUpload) error {
	r.upload = upload
	return nil
}

func (r *uploadRepository) GetPendingUpload(context.Context, int64) (*PendingUpload, error) {
	return r.upload, nil
}
func (r *uploadRepository) CompletePendingUpload(_ context.Context, _, userID int64, verify func(*PendingUpload) error) (*PendingUpload, error) {
	if r.upload == nil || r.upload.UserID != userID {
		return nil, nil
	}
	if err := verify(r.upload); err != nil {
		return nil, err
	}
	r.completed++
	if !r.available {
		return nil, apierrors.NewConflict("upload is no longer available")
	}
	r.upload.Status = StatusUploaded
	now := time.Now()
	r.upload.VerifiedAt = &now
	return r.upload, nil
}
func (r *uploadRepository) CancelPendingUpload(context.Context, int64, int64) (bool, error) {
	r.cancelled++
	return r.available, nil
}
func (r *uploadRepository) DeletePendingUpload(context.Context, int64) error { r.deleted++; return nil }

type testStorage struct {
	Storage
	deletes                        int
	err                            error
	metadata                       *ObjectMetadata
	headErr, errorRead, errorCopy  error
	data                           []byte
	headKeys, copiedFrom, copiedTo []string
}

func (s *testStorage) HeadObject(_ context.Context, key string) (*ObjectMetadata, error) {
	s.headKeys = append(s.headKeys, key)
	if s.headErr != nil {
		return nil, s.headErr
	}
	if s.metadata != nil {
		return s.metadata, nil
	}
	return &ObjectMetadata{Size: int64(len(testPNG)), ContentType: "image/png", ETag: "test-etag"}, nil
}
func (s *testStorage) ReadObjectPrefix(_ context.Context, _, _ string, size int64) ([]byte, error) {
	if s.errorRead != nil {
		return nil, s.errorRead
	}
	if s.data != nil {
		return s.data, nil
	}
	return testPNG[:min(size, int64(len(testPNG)))], nil
}
func (s *testStorage) CopyVerifiedObject(_ context.Context, source, destination, _, _ string) error {
	s.copiedFrom = append(s.copiedFrom, source)
	s.copiedTo = append(s.copiedTo, destination)
	return s.errorCopy
}

var testPNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl1fS8AAAAASUVORK5CYII=")

func (s *testStorage) Delete(context.Context, string) error { s.deletes++; return s.err }

func TestUploadCompletionAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name          string
		owner, entity int64
		category, key string
		expiry        time.Duration
		status        UploadStatus
		available     bool
		wantStatus    int
	}{
		{"valid", 1, 10, CategoryAttachment, "attachments/10/11111111-1111-1111-1111-111111111111.png", time.Minute, StatusRequested, true, 200},
		{"already uploaded", 1, 10, CategoryAttachment, "attachments/10/11111111-1111-1111-1111-111111111111.png", time.Minute, StatusUploaded, true, 200},
		{"wrong owner", 2, 10, CategoryAttachment, "attachments/10/11111111-1111-1111-1111-111111111111.png", time.Minute, StatusUploaded, true, 404},
		{"wrong scope", 1, 11, CategoryAttachment, "attachments/10/11111111-1111-1111-1111-111111111111.png", time.Minute, StatusUploaded, true, 400},
		{"wrong category", 1, 10, CategoryBanner, "attachments/10/11111111-1111-1111-1111-111111111111.png", time.Minute, StatusUploaded, true, 400},
		{"expired", 1, 10, CategoryAttachment, "attachments/10/11111111-1111-1111-1111-111111111111.png", -time.Minute, StatusUploaded, true, 400},
		{"cancelled", 1, 10, CategoryAttachment, "attachments/10/11111111-1111-1111-1111-111111111111.png", time.Minute, StatusCancelled, true, 400},
		{"concurrent consume", 1, 10, CategoryAttachment, "attachments/10/11111111-1111-1111-1111-111111111111.png", time.Minute, StatusUploaded, false, 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expiry := time.Now().Add(tc.expiry)
			repo := &uploadRepository{upload: &PendingUpload{ID: 99, UserID: tc.owner, Category: CategoryAttachment, ObjectKey: tc.key, UploadKey: "pending-uploads/" + tc.key, FileSize: int64(len(testPNG)), MimeType: "image/png", Status: tc.status, ExpiresAt: &expiry}, available: tc.available}
			svc := NewService(&testStorage{}, repo)
			u, err := svc.MarkScopedUploadComplete(context.Background(), 99, 1, tc.category, tc.entity)
			if tc.wantStatus == 200 {
				if err != nil || u.Status != StatusUploaded || repo.completed != 1 {
					t.Fatalf("completion failed: %v", err)
				}
				return
			}
			var apiErr *apierrors.APIError
			if !errors.As(err, &apiErr) || apiErr.Status != tc.wantStatus {
				t.Fatalf("expected %d, got %v", tc.wantStatus, err)
			}
			if tc.wantStatus != 409 && repo.completed != 0 {
				t.Fatal("unauthorized upload changed status")
			}
		})
	}
}

func TestCancelClaimsUploadBeforeDeletingObject(t *testing.T) {
	for _, tc := range []struct {
		name             string
		owner            int64
		available        bool
		storageErr       error
		deletes, records int
	}{
		{"foreign", 2, true, nil, 0, 0}, {"already consumed", 1, false, nil, 0, 0}, {"valid", 1, true, nil, 1, 0}, {"storage failure", 1, true, errors.New("storage error"), 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &uploadRepository{upload: &PendingUpload{ID: 99, UserID: tc.owner}, available: tc.available}
			store := &testStorage{err: tc.storageErr}
			svc := NewService(store, repo)
			_ = svc.CancelUpload(context.Background(), 99, 1)
			if store.deletes != tc.deletes || repo.deleted != tc.records {
				t.Fatalf("unexpected deletes: object %d, record %d", store.deletes, repo.deleted)
			}
		})
	}
}

func TestObjectKeyScope(t *testing.T) {
	key := "attachments/10/11111111-1111-1111-1111-111111111111"
	for _, tc := range []struct {
		key   string
		valid bool
	}{{key, true}, {key + ".png", true}, {key + ".old extension", true}, {key + "/../image.png", false}, {key + "\\image.png", false}, {key + "\n", false}, {"attachments/101/11111111-1111-1111-1111-111111111111.png", false}, {"avatars/10/11111111-1111-1111-1111-111111111111.png", false}} {
		if ObjectKeyMatchesScope(CategoryAttachment, 10, tc.key) != tc.valid {
			t.Errorf("unexpected scope match for %q", tc.key)
		}
	}
}

func TestCompleteUploadVerifiesStoredObject(t *testing.T) {
	validMetadata := ObjectMetadata{Size: int64(len(testPNG)), ContentType: "image/png", ETag: "test-etag"}
	for _, tc := range []struct {
		name                      string
		meta                      ObjectMetadata
		headErr, readErr, copyErr error
		data                      []byte
		want                      error
	}{
		{name: "valid", meta: validMetadata},
		{name: "missing", headErr: ErrObjectMissing, want: ErrObjectMissing},
		{name: "storage down", headErr: ErrStorageFailure, want: ErrStorageFailure},
		{name: "too large", meta: ObjectMetadata{Size: 26 * MB, ContentType: "image/png"}, want: ErrFileTooLarge},
		{name: "zero size", meta: ObjectMetadata{Size: 0, ContentType: "image/png"}, want: ErrUploadSizeMismatch},
		{name: "wrong size", meta: ObjectMetadata{Size: 1, ContentType: "image/png"}, want: ErrUploadSizeMismatch},
		{name: "wrong metadata", meta: ObjectMetadata{Size: int64(len(testPNG)), ContentType: "text/html"}, want: ErrUploadContentTypeMismatch},
		{name: "spoofed mime", meta: validMetadata, data: []byte("<html>fake image</html>"), want: ErrUploadContentTypeMismatch},
		{name: "changed during read", meta: validMetadata, readErr: ErrUploadChanged, want: ErrUploadChanged},
		{name: "changed during promotion", meta: validMetadata, copyErr: ErrUploadChanged, want: ErrUploadChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expiry := time.Now().Add(time.Minute)
			key := "attachments/10/11111111-1111-1111-1111-111111111111.png"
			repo := &uploadRepository{upload: &PendingUpload{ID: 1, UserID: 1, Category: CategoryAttachment, ObjectKey: key, UploadKey: "pending-uploads/" + key, FileSize: int64(len(testPNG)), MimeType: "image/png", Status: StatusRequested, ExpiresAt: &expiry}, available: true}
			store := &testStorage{metadata: &tc.meta, headErr: tc.headErr, errorRead: tc.readErr, errorCopy: tc.copyErr, data: tc.data}
			svc := NewService(store, repo)
			_, err := svc.MarkUploadComplete(context.Background(), 1, 1)
			if err != tc.want {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
			if tc.want != nil {
				if repo.completed != 0 {
					t.Fatal("invalid upload marked complete")
				}
				return
			}
			if repo.completed != 1 || len(store.copiedFrom) != 1 || store.copiedFrom[0] != repo.upload.UploadKey || store.copiedTo[0] != key {
				t.Fatal("verified upload was not promoted")
			}
			if _, err = svc.MarkUploadComplete(context.Background(), 1, 1); err != nil {
				t.Fatal(err)
			}
			if len(store.copiedFrom) != 1 || store.headKeys[len(store.headKeys)-1] != key {
				t.Fatal("retry did not verify immutable destination")
			}
		})
	}
}

func TestConsumedUploadCleanupPreservesFinalObject(t *testing.T) {
	store := &testStorage{}
	svc := &service{storage: store}
	u := &PendingUpload{ObjectKey: "final", UploadKey: "staging", Status: StatusConsumed}
	if err := svc.deleteUploadObjects(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	if store.deletes != 1 {
		t.Fatal("cleanup deleted more than staging object")
	}
}

func TestPlainTextSignatureCompatibility(t *testing.T) {
	for _, tc := range []struct {
		content string
		allowed bool
	}{
		{"ordinary text", true}, {`{"example":1}`, true}, {"a,b\n1,2\n", true}, {"<html>spoofed</html>", false}, {`<svg xmlns="http://www.w3.org/2000/svg"></svg>`, false},
	} {
		if matchesMediaSignature("text/plain", []byte(tc.content)) != tc.allowed {
			t.Errorf("unexpected text signature result for %q", tc.content)
		}
	}
	if matchesMediaSignature("text/plain", testPNG) {
		t.Fatal("binary image accepted as text")
	}
}

func TestCancelRetainsPrivateStagingUntilExpiry(t *testing.T) {
	key := "attachments/10/11111111-1111-1111-1111-111111111111.png"
	repo := &uploadRepository{upload: &PendingUpload{ID: 1, UserID: 1, ObjectKey: key, UploadKey: "pending-uploads/" + key, Status: StatusUploaded}, available: true}
	store := &recordedDeleteStorage{}
	svc := NewService(store, repo)
	if err := svc.CancelUpload(context.Background(), 1, 1); err != nil {
		t.Fatal(err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != key || repo.deleted != 0 {
		t.Fatalf("cancel removed the private staging object or its cleanup record")
	}
}

type recordedDeleteStorage struct {
	Storage
	deleted []string
}

func (s *recordedDeleteStorage) Delete(_ context.Context, key string) error {
	s.deleted = append(s.deleted, key)
	return nil
}
