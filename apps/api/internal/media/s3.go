package media

import (
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/logging"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	appConfig "github.com/synapse/api/internal/config"
)

type s3Storage struct {
	client        *s3.Client
	presignClient *s3.PresignClient
	bucket        string
}

// NewS3Storage initializes a new S3 storage implementation using AWS SDK v2
func NewS3Storage(ctx context.Context, cfg *appConfig.Config) (Storage, error) {
	awsCfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(cfg.AWSRegion),
		config.WithLogger(logging.Nop{}),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.AWSAccessKeyID,
			cfg.AWSSecretAccessKey,
			"",
		)),
	)
	if err != nil {
		return nil, fmt.Errorf("unable to load AWS config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.UsePathStyle = cfg.S3UsePathStyle
		if cfg.S3Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.S3Endpoint)
		}
	})

	presignClient := s3.NewPresignClient(client)

	return &s3Storage{
		client:        client,
		presignClient: presignClient,
		bucket:        cfg.S3Bucket,
	}, nil
}

// PresignPut generates a pre-signed URL for uploading an object to S3
func (s *s3Storage) PresignPut(ctx context.Context, key string, contentType string, size int64, expires time.Duration) (string, error) {
	req, err := s.presignClient.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
		IfNoneMatch:   aws.String("*"),
	}, s3.WithPresignExpires(expires))
	if err != nil {
		slog.Error("Failed to generate presigned PUT URL", "err", err)
		return "", ErrStorageFailure
	}

	return req.URL, nil
}

// HeadObject reads authoritative object metadata without downloading the body.
func (s *s3Storage) HeadObject(ctx context.Context, key string) (*ObjectMetadata, error) {
	result, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, mapObjectError(err)
	}
	if result.ContentLength == nil || result.ETag == nil || *result.ETag == "" {
		return nil, ErrStorageFailure
	}
	return &ObjectMetadata{Size: *result.ContentLength, ContentType: aws.ToString(result.ContentType), ETag: *result.ETag}, nil
}

// ReadObjectPrefix reads a bounded prefix from the same object identified by HEAD.
func (s *s3Storage) ReadObjectPrefix(ctx context.Context, key, etag string, size int64) ([]byte, error) {
	result, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), IfMatch: aws.String(etag), Range: aws.String(fmt.Sprintf("bytes=0-%d", size-1))})
	if err != nil {
		return nil, mapObjectError(err)
	}
	defer result.Body.Close()
	data, err := io.ReadAll(io.LimitReader(result.Body, size+1))
	if err != nil || int64(len(data)) != size {
		return nil, ErrStorageFailure
	}
	return data, nil
}

// CopyVerifiedObject promotes only the source version inspected by the verifier.
// The final key is never exposed through a presigned PUT URL.
func (s *s3Storage) CopyVerifiedObject(ctx context.Context, source, destination, etag, contentType string) error {
	_, err := s.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(destination),
		CopySource: aws.String(url.PathEscape(s.bucket + "/" + source)), CopySourceIfMatch: aws.String(etag),
		MetadataDirective: types.MetadataDirectiveReplace, ContentType: aws.String(contentType),
	})
	if err != nil {
		return mapObjectError(err)
	}
	return nil
}

func mapObjectError(err error) error {
	var apiErr smithy.APIError
	if stderrors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchKey", "NotFound":
			return ErrObjectMissing
		case "PreconditionFailed":
			return ErrUploadChanged
		}
	}
	var response *smithyhttp.ResponseError
	if stderrors.As(err, &response) {
		switch response.HTTPStatusCode() {
		case http.StatusNotFound:
			return ErrObjectMissing
		case http.StatusPreconditionFailed:
			return ErrUploadChanged
		}
	}
	slog.Error("storage object verification operation failed", "err", err)
	return ErrStorageFailure
}

// PresignGet generates a pre-signed URL for downloading an object from S3
func (s *s3Storage) PresignGet(ctx context.Context, key string, expires time.Duration) (string, error) {
	req, err := s.presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket:               aws.String(s.bucket),
		Key:                  aws.String(key),
		ResponseCacheControl: aws.String("private, no-store"),
	}, s3.WithPresignExpires(expires))
	if err != nil {
		slog.Error("Failed to generate presigned GET URL", "err", err)
		return "", ErrStorageFailure
	}

	return req.URL, nil
}

// Delete removes an object from S3
func (s *s3Storage) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		slog.Error("Failed to delete storage object", "err", err)
		return ErrStorageFailure
	}

	return nil
}
