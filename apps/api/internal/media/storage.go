package media

import (
	"context"
	"time"
)

// ObjectMetadata describes the stored object returned by S3.
type ObjectMetadata struct {
	Size        int64
	ContentType string
	ETag        string
}

// Storage defines the interface for underlying object storage operations.
type Storage interface {
	PresignPut(ctx context.Context, key string, contentType string, size int64, expires time.Duration) (string, error)
	HeadObject(ctx context.Context, key string) (*ObjectMetadata, error)
	ReadObjectPrefix(ctx context.Context, key, etag string, size int64) ([]byte, error)
	CopyVerifiedObject(ctx context.Context, source, destination, etag, contentType string) error
	PresignGet(ctx context.Context, key string, expires time.Duration) (string, error)
	Delete(ctx context.Context, key string) error
}
