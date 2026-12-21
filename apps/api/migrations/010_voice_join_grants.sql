-- +goose Up
CREATE TABLE voice_join_grants (
    guild_id BIGINT NOT NULL,
    channel_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    generation TEXT NOT NULL,
    can_speak BOOLEAN NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (guild_id, channel_id, user_id)
);
CREATE INDEX voice_join_grants_expires_idx ON voice_join_grants (expires_at);

-- +goose Down
DROP TABLE voice_join_grants;
