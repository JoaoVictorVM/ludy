-- +goose Up
CREATE TABLE users (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    telegram_user_id BIGINT      NOT NULL UNIQUE,
    language         TEXT        NOT NULL DEFAULT 'pt-BR',
    timezone         TEXT        NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE users;
