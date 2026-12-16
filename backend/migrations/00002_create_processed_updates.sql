-- +goose Up
CREATE TABLE processed_updates (
    update_id   BIGINT      PRIMARY KEY,
    received_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE processed_updates;
