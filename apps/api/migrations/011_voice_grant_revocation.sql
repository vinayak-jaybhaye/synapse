-- +goose Up
ALTER TABLE voice_join_grants ADD COLUMN revoked BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE voice_join_grants DROP COLUMN revoked;
