-- +goose Up
-- The guided command each user has in progress, at most one.
CREATE TABLE workflow_sessions (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT      NOT NULL UNIQUE REFERENCES users (id),
    step       TEXT        NOT NULL,
    state      JSONB       NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE workflow_sessions;
