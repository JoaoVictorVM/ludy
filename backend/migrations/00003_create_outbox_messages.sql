-- +goose Up
CREATE TABLE outbox_messages (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    chat_id    BIGINT      NOT NULL,
    text       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);

-- Messages of a chat are sent oldest first.
CREATE INDEX outbox_messages_chat_id_id_idx ON outbox_messages (chat_id, id);

-- +goose Down
DROP TABLE outbox_messages;
