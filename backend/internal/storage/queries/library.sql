-- name: FindLibraryGames :many
-- Games in the user's library that have one of the IGDB IDs or whose title
-- contains the text, the best matches first.
SELECT g.* FROM games g
JOIN library_entries l ON l.game_id = g.id
WHERE l.user_id = @user_id
  AND (g.igdb_id = ANY(@igdb_ids::bigint[]) OR strpos(lower(g.title), lower(@title::text)) > 0)
ORDER BY coalesce(g.igdb_id = ANY(@igdb_ids::bigint[]), false) DESC,
         lower(g.title) = lower(@title::text) DESC,
         g.title, g.id
LIMIT @max_games;

-- name: GetGame :one
SELECT * FROM games WHERE id = @id;

-- name: GetGameByIGDBID :one
SELECT * FROM games WHERE igdb_id = @igdb_id::bigint;

-- name: FindManualLibraryGame :one
SELECT g.* FROM games g
JOIN library_entries l ON l.game_id = g.id
WHERE l.user_id = @user_id AND g.source = 'manual' AND lower(g.title) = lower(@title::text)
ORDER BY g.id
LIMIT 1;

-- name: CreateManualGame :one
INSERT INTO games (source, title, created_at)
VALUES ('manual', @title, @now)
RETURNING *;

-- name: CreateIGDBGame :exec
-- UpdateIGDBGame fills in what else the catalog tells.
INSERT INTO games (source, igdb_id, title, created_at)
VALUES ('igdb', @igdb_id::bigint, @title, @now);

-- name: UpdateIGDBGame :one
-- metadata_updated_at is null when the catalog could not tell everything.
UPDATE games
SET title = @title, description = @description, cover_url = @cover_url, release_year = @release_year,
    genres = @genres, themes = @themes, platforms = @platforms, metadata_updated_at = @metadata_updated_at
WHERE igdb_id = @igdb_id::bigint
RETURNING *;

-- name: ListOutdatedIGDBGames :many
-- IGDB IDs, in order and after the given one, of the games whose metadata was
-- obtained before the given time or never completely.
SELECT igdb_id::bigint FROM games
WHERE igdb_id > @after::bigint
  AND (metadata_updated_at IS NULL OR metadata_updated_at < @obtained_before::timestamptz)
ORDER BY igdb_id
LIMIT @max_games;

-- name: DeleteIGDBCompletionEstimates :exec
DELETE FROM game_completion_estimates WHERE game_id = @game_id AND source = 'igdb';

-- name: CreateIGDBCompletionEstimate :exec
INSERT INTO game_completion_estimates (game_id, mode, source, duration_seconds, submissions, updated_at)
VALUES (@game_id, @mode, 'igdb', @duration_seconds, @submissions, @updated_at);

-- name: CreateLibraryEntry :one
-- Returns no row when the game is already in the library.
INSERT INTO library_entries (user_id, game_id, created_at)
VALUES (@user_id, @game_id, @now)
ON CONFLICT (user_id, game_id) DO NOTHING
RETURNING id;

-- name: GetLibraryEntryID :one
SELECT id FROM library_entries WHERE user_id = @user_id AND game_id = @game_id;

-- name: CreatePlayLaterEntry :one
-- Returns no row when the library entry already has an active one.
INSERT INTO play_later_entries (library_entry_id, created_at)
VALUES (@library_entry_id, @now)
ON CONFLICT (library_entry_id) WHERE status = 'active' DO NOTHING
RETURNING id;

-- name: ResolvePlayLaterEntries :many
-- At most one is active.
UPDATE play_later_entries SET status = 'resolved'
WHERE library_entry_id = @library_entry_id AND status = 'active'
RETURNING id;

-- name: CreateGameAccess :one
INSERT INTO game_accesses (library_entry_id, type, platform, store, format, lender, due_on, created_at)
VALUES (@library_entry_id, @type, @platform, @store, @format, @lender, @due_on, @now)
RETURNING id;

-- name: CreatePurchaseWish :one
INSERT INTO purchase_wishes (library_entry_id, platform, store, created_at)
VALUES (@library_entry_id, @platform, @store, @now)
RETURNING id;

-- name: ResolvePurchaseWishes :many
UPDATE purchase_wishes SET status = 'resolved'
WHERE library_entry_id = @library_entry_id AND status = 'active'
RETURNING id, platform, store;

-- name: RecordOperation :exec
INSERT INTO operations (user_id, update_id, kind, target_id, data, created_at)
VALUES (@user_id, @update_id, @kind, @target_id, @data, @now);
