-- +goose Up
-- Address of an image shown above the text; null without one.
ALTER TABLE outbox_messages ADD COLUMN image_url TEXT;

-- +goose Down
ALTER TABLE outbox_messages DROP COLUMN image_url;
