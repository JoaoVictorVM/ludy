-- name: AddOutboxMessage :exec
INSERT INTO outbox_messages (chat_id, update_id, text, image_url, buttons, created_at)
VALUES (@chat_id, @update_id, @text, @image_url, @buttons, @created_at);

-- name: NextOutboxMessage :one
SELECT * FROM outbox_messages
WHERE chat_id = @chat_id
ORDER BY id
LIMIT 1;

-- name: DeleteOutboxMessage :exec
DELETE FROM outbox_messages WHERE id = @id;

-- name: DeleteOutboxMessagesOfUpdate :exec
DELETE FROM outbox_messages WHERE update_id = @update_id;
