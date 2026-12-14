-- name: UpsertAuthorizedUser :exec
INSERT INTO users (telegram_user_id, timezone, created_at, updated_at)
VALUES (@telegram_user_id, @timezone, @now, @now)
ON CONFLICT (telegram_user_id) DO UPDATE
SET timezone = EXCLUDED.timezone,
    updated_at = EXCLUDED.updated_at
WHERE users.timezone IS DISTINCT FROM EXCLUDED.timezone;

-- name: GetUserByTelegramID :one
SELECT * FROM users WHERE telegram_user_id = @telegram_user_id;
