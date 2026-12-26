-- name: ListOperations :many
-- What the interaction with the given update changed.
SELECT kind, target_id, data FROM operations
WHERE user_id = @user_id AND update_id = @update_id
ORDER BY id;

-- name: ReactivateGameAccess :exec
UPDATE game_accesses SET status = 'active', ended_on = NULL WHERE id = @id;

-- name: ReactivatePurchaseWish :exec
UPDATE purchase_wishes SET status = 'active' WHERE id = @id;

-- name: ReactivatePlayLaterEntry :exec
UPDATE play_later_entries SET status = 'active' WHERE id = @id;
