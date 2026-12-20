-- +goose Up
ALTER TABLE pending_uploads
    ADD COLUMN upload_key TEXT,
    ADD COLUMN verified_at TIMESTAMPTZ;

-- A previous profile/guild update may have saved the media key without
-- deleting its pending row. Protect any object already referenced by saved data.
UPDATE pending_uploads p
SET status = 'CONSUMED'
WHERE status <> 'CONSUMED' AND (
    EXISTS (SELECT 1 FROM users u WHERE u.avatar_key = p.object_key OR u.banner_key = p.object_key)
    OR EXISTS (SELECT 1 FROM guilds g WHERE g.icon_key = p.object_key OR g.banner_key = p.object_key)
    OR EXISTS (SELECT 1 FROM message_attachments a WHERE a.storage_key = p.object_key)
);

-- Existing in-flight PUT URLs point at object_key. Retain that key as the
-- source and allocate a different destination so those URLs cannot overwrite
-- a verified object. Existing consumed media references are unaffected.
UPDATE pending_uploads
SET upload_key = object_key,
    object_key = split_part(object_key, '/', 1) || '/' || split_part(object_key, '/', 2) || '/' || gen_random_uuid()::text,
    expires_at = COALESCE(expires_at, NOW()),
    status = CASE WHEN status = 'UPLOADED' THEN 'REQUESTED' ELSE status END
WHERE status <> 'CONSUMED'
  AND object_key ~ '^(avatars|banners|guild-icons|attachments)/[1-9][0-9]*/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}[^/]*$';

-- Malformed legacy keys cannot be verified or promoted.
UPDATE pending_uploads
SET status = 'EXPIRED', expires_at = COALESCE(expires_at, NOW())
WHERE status <> 'CONSUMED' AND upload_key IS NULL;

-- Include consumed rows that still own a temporary upload object.
DROP INDEX IF EXISTS idx_pending_uploads_expired;
CREATE INDEX idx_pending_uploads_expired ON pending_uploads(expires_at)
    WHERE status != 'CONSUMED' OR upload_key IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_pending_uploads_expired;
ALTER TABLE pending_uploads DROP COLUMN verified_at, DROP COLUMN upload_key;
CREATE INDEX idx_pending_uploads_expired ON pending_uploads(expires_at) WHERE status != 'CONSUMED';
