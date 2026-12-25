-- +goose Up
-- Operations that only run once the user approves them.
CREATE TABLE pending_actions (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES users (id),
    -- The Telegram update that prepared it, whose reply has its buttons.
    update_id   BIGINT      NOT NULL UNIQUE,
    operation   TEXT        NOT NULL CHECK (operation IN ('deletion')),
    arguments   JSONB       NOT NULL,
    -- Of everything the operation affects, as shown to the user.
    fingerprint TEXT        NOT NULL,
    -- Replaced means that the target changed, so approving it did nothing.
    status      TEXT        NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'consumed', 'canceled', 'expired', 'replaced')),
    -- The Telegram message with its buttons, null until it is sent.
    message_id  BIGINT,
    created_at  TIMESTAMPTZ NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL
);

-- The Telegram update a message answers; null in those stored before this.
ALTER TABLE outbox_messages ADD COLUMN update_id BIGINT;

-- +goose Down
ALTER TABLE outbox_messages DROP COLUMN update_id;
DROP TABLE pending_actions;
