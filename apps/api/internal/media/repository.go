package media

import (
	"context"
	"database/sql"
	"time"

	"github.com/synapse/api/internal/errors"
)

type Repository interface {
	CreatePendingUpload(ctx context.Context, upload *PendingUpload) error
	GetPendingUpload(ctx context.Context, id int64) (*PendingUpload, error)
	CompletePendingUpload(ctx context.Context, id, userID int64, verify func(*PendingUpload) error) (*PendingUpload, error)
	CancelPendingUpload(ctx context.Context, id, userID int64) (bool, error)
	DeletePendingUpload(ctx context.Context, id int64) error
	GetExpiredUploads(ctx context.Context) ([]PendingUpload, error)
	UpdateStatusByKey(ctx context.Context, key string, status UploadStatus, expiresAt time.Time) error
}

type pgRepository struct{ db *sql.DB }

func NewPGRepository(db *sql.DB) Repository { return &pgRepository{db: db} }

const uploadColumns = `id, user_id, object_key, category, file_name, mime_type, file_size, status, created_at, expires_at, upload_key, verified_at`

func scanPendingUpload(row interface{ Scan(...any) error }) (*PendingUpload, error) {
	var u PendingUpload
	var uploadKey sql.NullString
	err := row.Scan(&u.ID, &u.UserID, &u.ObjectKey, &u.Category, &u.FileName, &u.MimeType, &u.FileSize, &u.Status, &u.CreatedAt, &u.ExpiresAt, &uploadKey, &u.VerifiedAt)
	if err != nil {
		return nil, err
	}
	u.UploadKey = uploadKey.String
	return &u, nil
}

func (r *pgRepository) CreatePendingUpload(ctx context.Context, u *PendingUpload) error {
	query := `INSERT INTO pending_uploads (` + uploadColumns + `) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,''),$12)`
	_, err := r.db.ExecContext(ctx, query, u.ID, u.UserID, u.ObjectKey, u.Category, u.FileName, u.MimeType, u.FileSize, u.Status, u.CreatedAt, u.ExpiresAt, u.UploadKey, u.VerifiedAt)
	return err
}
func (r *pgRepository) GetPendingUpload(ctx context.Context, id int64) (*PendingUpload, error) {
	u, err := scanPendingUpload(r.db.QueryRowContext(ctx, `SELECT `+uploadColumns+` FROM pending_uploads WHERE id=$1`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return u, err
}

// Lock the upload while the verifier inspects and promotes it to its final key.
// Cancellation, cleanup and competing completion requests cannot race the copy.
func (r *pgRepository) CompletePendingUpload(ctx context.Context, id, userID int64, verify func(*PendingUpload) error) (*PendingUpload, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	u, err := scanPendingUpload(tx.QueryRowContext(ctx, `SELECT `+uploadColumns+` FROM pending_uploads WHERE id=$1 AND user_id=$2 FOR UPDATE`, id, userID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := verify(u); err != nil {
		return nil, err
	}
	err = tx.QueryRowContext(ctx, `UPDATE pending_uploads SET status=$1, verified_at=COALESCE(verified_at,clock_timestamp())
 WHERE id=$2 AND user_id=$3 AND status IN ($4,$5,$1) AND expires_at>clock_timestamp() RETURNING verified_at`, StatusUploaded, id, userID, StatusRequested, StatusUploading).Scan(&u.VerifiedAt)
	if err == sql.ErrNoRows {
		return nil, errors.NewConflict("upload is no longer available")
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	u.Status = StatusUploaded
	return u, nil
}

func (r *pgRepository) CancelPendingUpload(ctx context.Context, id, userID int64) (bool, error) {
	result, err := r.db.ExecContext(ctx, `UPDATE pending_uploads SET status=$1, expires_at=COALESCE(expires_at,clock_timestamp()) WHERE id=$2 AND user_id=$3 AND status!=$4`, StatusCancelled, id, userID, StatusConsumed)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// ConsumeVerifiedUploads claims the uploaded media within the same transaction
// that saves the profile or guild reference. An expired, cancelled, changed or
// previously consumed upload rolls the entire settings update back.
func ConsumeVerifiedUploads(ctx context.Context, tx *sql.Tx, userID, entityID int64, uploads []*PendingUpload) error {
	for _, upload := range uploads {
		if upload == nil || !ObjectKeyMatchesScope(upload.Category, entityID, upload.ObjectKey) {
			return errors.NewBadRequest("invalid media scope")
		}
		result, err := tx.ExecContext(ctx, `
   UPDATE pending_uploads SET status = $1
   WHERE id = $2 AND user_id = $3 AND category = $4 AND object_key = $5
     AND status = $6 AND verified_at IS NOT NULL AND expires_at > clock_timestamp()
  `, StatusConsumed, upload.ID, userID, upload.Category, upload.ObjectKey, StatusUploaded)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.NewConflict("upload is no longer available")
		}
	}
	return nil
}

func (r *pgRepository) DeletePendingUpload(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM pending_uploads WHERE id=$1`, id)
	return err
}

// Claim expired records before deleting their objects. SKIP LOCKED avoids
// interfering with an in-progress verification transaction.
func (r *pgRepository) GetExpiredUploads(ctx context.Context) ([]PendingUpload, error) {
	rows, err := r.db.QueryContext(ctx, `WITH expired AS (
 SELECT id FROM pending_uploads
 WHERE expires_at < clock_timestamp() AND (status != $1 OR upload_key IS NOT NULL)
 ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED
 ) UPDATE pending_uploads SET status=CASE WHEN status=$1 THEN $1 ELSE $2 END
 WHERE id IN (SELECT id FROM expired) RETURNING `+uploadColumns, StatusConsumed, StatusExpired)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var uploads []PendingUpload
	for rows.Next() {
		u, err := scanPendingUpload(rows)
		if err != nil {
			return nil, err
		}
		uploads = append(uploads, *u)
	}
	return uploads, rows.Err()
}

func (r *pgRepository) UpdateStatusByKey(ctx context.Context, key string, status UploadStatus, expiresAt time.Time) error {
	_, err := r.db.ExecContext(ctx, `UPDATE pending_uploads SET status=$1, expires_at=GREATEST(COALESCE(expires_at,$2),$2) WHERE object_key=$3`, status, expiresAt, key)
	return err
}
