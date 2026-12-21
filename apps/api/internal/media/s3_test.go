package media

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	appconfig "github.com/synapse/api/internal/config"
)

// The integration test uses a disposable S3 bucket on the configured emulator.
func TestS3VerifyAndPromoteUpload(t *testing.T) {
	endpoint := os.Getenv("TEST_MEDIA_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("TEST_MEDIA_S3_ENDPOINT is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	bucket := fmt.Sprintf("synapse-verify-%d", time.Now().UnixNano())
	storage, err := NewS3Storage(ctx, &appconfig.Config{AWSRegion: "us-east-1", AWSAccessKeyID: "test", AWSSecretAccessKey: "test", S3Bucket: bucket, S3Endpoint: endpoint, S3UsePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	client := storage.(*s3Storage).client
	if _, err = client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		result, _ := client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{Bucket: aws.String(bucket)})
		if result != nil {
			for _, object := range result.Contents {
				_, _ = client.DeleteObject(context.Background(), &s3.DeleteObjectInput{Bucket: aws.String(bucket), Key: object.Key})
			}
		}
		_, _ = client.DeleteBucket(context.Background(), &s3.DeleteBucketInput{Bucket: aws.String(bucket)})
	}()
	put := func(url, contentType string, data []byte, wantStatus int) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("If-None-Match", "*")
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != wantStatus {
			body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
			t.Fatalf("PUT failed (%d): %s", response.StatusCode, body)
		}
	}
	for _, tc := range []struct {
		name, contentType string
		data              []byte
		want              error
	}{
		{"valid", "image/png", testPNG, nil},
		{"wrong stored MIME", "text/plain", testPNG, ErrUploadContentTypeMismatch},
		{"spoofed signature", "image/png", bytes.Repeat([]byte("x"), len(testPNG)), ErrUploadContentTypeMismatch},
		{"wrong stored size", "image/png", testPNG[:8], ErrUploadSizeMismatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &uploadRepository{available: true}
			svc := NewService(storage, repo)
			resp, err := svc.GenerateUploadURL(ctx, 1, 10, &UploadRequest{Category: CategoryAttachment, Extension: ".png", FileName: "image.png", Size: int64(len(testPNG)), ContentType: "image/png"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = svc.MarkUploadComplete(ctx, resp.UploadID, 1); err != ErrObjectMissing {
				t.Fatalf("missing object accepted: %v", err)
			}
			if _, err = storage.HeadObject(ctx, resp.ObjectKey); err != ErrObjectMissing {
				t.Fatalf("destination exists before verification: %v", err)
			}
			if len(tc.data) != len(testPNG) {
				// Even if an incorrect size reaches storage, completion must reject it.
				_, err := client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String(repo.upload.UploadKey), ContentType: aws.String(tc.contentType), Body: bytes.NewReader(tc.data)})
				if err != nil {
					t.Fatal(err)
				}
			} else {
				put(resp.UploadURL, tc.contentType, tc.data, http.StatusOK)
			}
			_, err = svc.MarkUploadComplete(ctx, resp.UploadID, 1)
			if err != tc.want {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
			if tc.want != nil {
				if _, err = storage.HeadObject(ctx, resp.ObjectKey); err != ErrObjectMissing {
					t.Fatalf("rejected upload reached final key: %v", err)
				}
				return
			}
			final, err := storage.HeadObject(ctx, resp.ObjectKey)
			if err != nil {
				t.Fatal(err)
			}
			before, err := storage.HeadObject(ctx, repo.upload.UploadKey)
			if err != nil {
				t.Fatal(err)
			}
			put(resp.UploadURL, "image/png", bytes.Repeat([]byte("x"), len(testPNG)), http.StatusPreconditionFailed)
			// Even a privileged overwrite of staging never changes the final media.
			if _, err := client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String(repo.upload.UploadKey), ContentType: aws.String("image/png"), Body: bytes.NewReader(bytes.Repeat([]byte("x"), len(testPNG)))}); err != nil {
				t.Fatal(err)
			}
			after, err := storage.HeadObject(ctx, resp.ObjectKey)
			if err != nil || after.ETag != final.ETag {
				t.Fatalf("verified object changed after replay: %v", err)
			}
			if err := storage.CopyVerifiedObject(ctx, repo.upload.UploadKey, resp.ObjectKey+".other", before.ETag, "image/png"); err != ErrUploadChanged {
				t.Fatalf("stale source ETag was accepted: %v", err)
			}
			if _, err := svc.MarkUploadComplete(ctx, resp.UploadID, 1); err != nil {
				t.Fatalf("verified upload retry failed: %v", err)
			}
		})
	}
}

func TestPresignedPutBindsDeclaredSize(t *testing.T) {
	ctx := context.Background()
	storage, err := NewS3Storage(ctx, &appconfig.Config{AWSRegion: "us-east-1", AWSAccessKeyID: "test", AWSSecretAccessKey: "test", S3Bucket: "test-bucket", S3Endpoint: "http://127.0.0.1:4566", S3UsePathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := storage.PresignPut(ctx, "pending-uploads/test", "image/png", 123, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	signed := strings.Split(parsed.Query().Get("X-Amz-SignedHeaders"), ";")
	for _, required := range []string{"content-length", "if-none-match"} {
		found := false
		for _, header := range signed {
			if header == required {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("presigned upload does not bind %s", required)
		}
	}
}
