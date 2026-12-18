-- +goose Up
-- Rows of buttons shown below the message; null without any.
ALTER TABLE outbox_messages ADD COLUMN buttons JSONB;

-- +goose Down
ALTER TABLE outbox_messages DROP COLUMN buttons;
