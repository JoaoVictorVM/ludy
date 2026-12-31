-- name: ListLibraryGames :many
-- The games in the user's library that pass one filter, by title. The genre and
-- the year only matter to the filters about them.
SELECT g.* FROM games g
JOIN library_entries l ON l.game_id = g.id
WHERE l.user_id = @user_id AND CASE @filter::text
    WHEN 'all' THEN true
    WHEN 'collection' THEN EXISTS (
        SELECT FROM game_accesses a WHERE a.library_entry_id = l.id AND a.type = 'owned' AND a.status = 'active')
    WHEN 'not_started' THEN EXISTS (
        SELECT FROM game_accesses a WHERE a.library_entry_id = l.id AND a.type = 'owned' AND a.status = 'active')
        AND NOT EXISTS (SELECT FROM playthroughs p WHERE p.library_entry_id = l.id)
    WHEN 'no_access' THEN NOT EXISTS (SELECT FROM game_accesses a WHERE a.library_entry_id = l.id)
    WHEN 'no_playthrough' THEN NOT EXISTS (SELECT FROM playthroughs p WHERE p.library_entry_id = l.id)
    WHEN 'wishes' THEN EXISTS (
        SELECT FROM purchase_wishes w WHERE w.library_entry_id = l.id AND w.status = 'active')
    WHEN 'play_later' THEN EXISTS (
        SELECT FROM play_later_entries e WHERE e.library_entry_id = l.id AND e.status = 'active')
    WHEN 'completed' THEN EXISTS (
        SELECT FROM playthroughs p JOIN playthrough_events e ON e.playthrough_id = p.id
        WHERE p.library_entry_id = l.id AND e.kind = 'completed' AND extract(year FROM e.occurred_on) = @year::int)
    WHEN 'genre' THEN g.genres @> to_jsonb(@genre::text)
    -- The other filters are the states of a playthrough.
    ELSE EXISTS (SELECT FROM playthroughs p WHERE p.library_entry_id = l.id AND p.status = @filter::text)
END
ORDER BY lower(g.title), g.id;

-- name: ListLibraryGenres :many
SELECT DISTINCT jsonb_array_elements_text(g.genres)::text AS genre FROM games g
JOIN library_entries l ON l.game_id = g.id
WHERE l.user_id = @user_id
ORDER BY genre;

-- name: ListGameAccesses :many
SELECT * FROM game_accesses WHERE library_entry_id = @library_entry_id ORDER BY id;

-- name: ListPurchaseWishes :many
SELECT * FROM purchase_wishes WHERE library_entry_id = @library_entry_id ORDER BY id;

-- name: ListPlayLaterEntries :many
SELECT * FROM play_later_entries WHERE library_entry_id = @library_entry_id ORDER BY id;

-- name: ListPlaythroughEvents :many
SELECT * FROM playthrough_events WHERE playthrough_id = @playthrough_id ORDER BY id;

-- name: ListRatings :many
SELECT id, rating::float8 FROM rating_history WHERE playthrough_id = @playthrough_id ORDER BY id;

-- name: ListNotes :many
SELECT * FROM notes WHERE library_entry_id = @library_entry_id ORDER BY id;

-- name: EndGameAccess :one
-- Returns no row when the user has no such access active.
UPDATE game_accesses a SET status = 'ended', ended_on = @ended_on::date
FROM library_entries l JOIN games g ON g.id = l.game_id
WHERE a.id = @id AND a.status = 'active' AND l.id = a.library_entry_id AND l.user_id = @user_id
RETURNING sqlc.embed(a), g.id AS game_id, g.title;

-- name: CancelPurchaseWish :one
-- Returns no row when the user has no such wish active.
UPDATE purchase_wishes w SET status = 'canceled'
FROM library_entries l JOIN games g ON g.id = l.game_id
WHERE w.id = @id AND w.status = 'active' AND l.id = w.library_entry_id AND l.user_id = @user_id
RETURNING sqlc.embed(w), g.id AS game_id, g.title;

-- name: CancelPlayLaterEntry :one
-- Returns no row when the user has no such entry active.
UPDATE play_later_entries e SET status = 'canceled'
FROM library_entries l JOIN games g ON g.id = l.game_id
WHERE e.id = @id AND e.status = 'active' AND l.id = e.library_entry_id AND l.user_id = @user_id
RETURNING g.id AS game_id, g.title;
