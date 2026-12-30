-- name: LinkManualGame :exec
-- UpdateIGDBGame fills in what else the catalog tells.
UPDATE games SET source = 'igdb', igdb_id = @igdb_id::bigint WHERE id = @id AND source = 'manual';

-- name: ChangeGameOfLibraryEntry :exec
UPDATE library_entries SET game_id = @to_game_id WHERE user_id = @user_id AND game_id = @from_game_id;

-- name: ChangeGameOfOperations :exec
-- Lets what was recorded about a game still be undone after its records became
-- those of another.
UPDATE operations
SET data = jsonb_set(data, '{game_id}', to_jsonb(@to_game_id::bigint)),
    target_id = CASE WHEN kind = 'manual_game_created' THEN @to_game_id ELSE target_id END
WHERE user_id = @user_id AND data -> 'game_id' = to_jsonb(@from_game_id::bigint);

-- name: ChangeGameOfPendingDeletions :exec
-- Lets a deletion prepared before still find its record.
UPDATE pending_actions SET arguments = jsonb_set(arguments, '{game_id}', to_jsonb(@to_game_id::bigint))
WHERE user_id = @user_id AND operation = 'deletion' AND status = 'pending'
  AND arguments -> 'game_id' = to_jsonb(@from_game_id::bigint);

-- name: MoveGameAccesses :exec
UPDATE game_accesses SET library_entry_id = @to_entry_id WHERE library_entry_id = @from_entry_id;

-- name: MovePurchaseWishes :exec
UPDATE purchase_wishes SET library_entry_id = @to_entry_id WHERE library_entry_id = @from_entry_id;

-- name: MovePlayLaterEntries :exec
UPDATE play_later_entries SET library_entry_id = @to_entry_id WHERE library_entry_id = @from_entry_id;

-- name: MovePlaythroughs :exec
UPDATE playthroughs SET library_entry_id = @to_entry_id WHERE library_entry_id = @from_entry_id;

-- name: MoveNotes :exec
UPDATE notes SET library_entry_id = @to_entry_id WHERE library_entry_id = @from_entry_id;
