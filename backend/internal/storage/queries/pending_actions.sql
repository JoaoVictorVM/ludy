-- name: CreatePendingAction :one
INSERT INTO pending_actions (user_id, update_id, operation, arguments, fingerprint, created_at, expires_at)
VALUES (@user_id, @update_id, @operation, @arguments, @fingerprint, @now, @expires_at)
RETURNING id;

-- name: LockPendingAction :one
-- Keeps the action from changing until the end of the transaction.
SELECT * FROM pending_actions WHERE id = @id AND user_id = @user_id FOR UPDATE;

-- name: SetPendingActionStatus :exec
UPDATE pending_actions SET status = @status WHERE id = @id;

-- name: SetPendingActionMessage :exec
-- Tells which message has the buttons of the action the update prepared, if any.
UPDATE pending_actions SET message_id = @message_id WHERE update_id = @update_id;

-- name: ExpirePendingAction :exec
UPDATE pending_actions SET status = 'expired' WHERE id = @id AND status = 'pending';

-- name: GetExpiredPendingActionMessage :one
-- Returns no row when the action did not expire. The message is null when it was
-- not sent, and waiting tells whether it still will be. The chat is the private
-- one, whose ID is the user's.
SELECT u.telegram_user_id AS chat_id, a.message_id,
       EXISTS (SELECT FROM outbox_messages o WHERE o.update_id = a.update_id) AS waiting
FROM pending_actions a JOIN users u ON u.id = a.user_id
WHERE a.id = @id AND a.status = 'expired';
