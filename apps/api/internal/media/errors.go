package media

import "github.com/synapse/api/internal/errors"

var (
	ErrInvalidCategory           = errors.NewBadRequest("invalid media category")
	ErrInvalidMimeType           = errors.NewBadRequest("invalid mime type for category")
	ErrFileTooLarge              = errors.NewBadRequest("file size exceeds maximum allowed for category")
	ErrObjectMissing             = errors.NewBadRequest("uploaded object not found")
	ErrUploadSizeMismatch        = errors.NewBadRequest("uploaded object size does not match the declared file size")
	ErrUploadContentTypeMismatch = errors.NewBadRequest("uploaded object content type does not match the declared file type")
	ErrUploadChanged             = errors.NewConflict("uploaded object changed during verification")
	ErrStorageFailure            = errors.NewInternal("storage operation failed")
)
