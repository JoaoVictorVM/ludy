-- Nothing is deleted in cascade: whoever deletes a row deletes first those that
-- depend on it, or the database refuses.

-- name: DeleteNote :exec
DELETE FROM notes WHERE id = @id;

-- name: DeleteRating :exec
DELETE FROM rating_history WHERE id = @id;

-- name: DeletePlaySession :exec
DELETE FROM play_sessions WHERE id = @id;

-- name: DeletePlaytimeTotal :exec
DELETE FROM playtime_totals WHERE id = @id;

-- name: DeletePlaythroughEvent :exec
DELETE FROM playthrough_events WHERE id = @id;

-- name: DeletePlaythrough :exec
DELETE FROM playthroughs WHERE id = @id;

-- name: DeleteGameAccess :exec
DELETE FROM game_accesses WHERE id = @id;

-- name: DeletePurchaseWish :exec
DELETE FROM purchase_wishes WHERE id = @id;

-- name: DeletePlayLaterEntry :exec
DELETE FROM play_later_entries WHERE id = @id;

-- name: DeleteLibraryEntry :exec
DELETE FROM library_entries WHERE id = @id;

-- name: DeleteManualGame :exec
DELETE FROM games WHERE id = @id AND source = 'manual';
