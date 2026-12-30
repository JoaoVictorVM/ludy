-- name: ListOperations :many
-- What the interaction with the given update changed, and whether another one
-- changed the same record after it or merged another entry into that of the game. Kinds are the record's and what was done to it.
SELECT o.kind, o.target_id, o.data, EXISTS (
    SELECT FROM operations later
    WHERE later.user_id = o.user_id AND later.target_id = o.target_id AND later.id > o.id AND later.update_id <> o.update_id
      AND regexp_replace(later.kind, '_[a-z]+$', '') = regexp_replace(o.kind, '_[a-z]+$', '')
) AS changed_since, EXISTS (
    SELECT FROM operations later
    WHERE later.user_id = o.user_id AND later.id > o.id AND later.kind = 'library_entry_merged'
      AND later.data -> 'game_id' = o.data -> 'game_id'
) AS merged_since
FROM operations o
WHERE o.user_id = @user_id AND o.update_id = @update_id
ORDER BY o.id;

-- name: ReactivateGameAccess :exec
UPDATE game_accesses SET status = 'active', ended_on = NULL WHERE id = @id;

-- name: ReactivatePurchaseWish :exec
UPDATE purchase_wishes SET status = 'active' WHERE id = @id;

-- name: ReactivatePlayLaterEntry :exec
UPDATE play_later_entries SET status = 'active' WHERE id = @id;
