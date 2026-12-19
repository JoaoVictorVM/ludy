-- name: CreatePlaythrough :one
-- Returns no row when it is open and the library entry already has an open one.
INSERT INTO playthroughs (library_entry_id, status, created_at)
VALUES (@library_entry_id, @status, @now)
ON CONFLICT (library_entry_id) WHERE status IN ('playing', 'paused') DO NOTHING
RETURNING id;

-- name: ListPlaythroughs :many
-- The playthroughs of a game, the oldest first, with the days they started and
-- last changed state, null when unknown.
SELECT p.id, p.status,
       (SELECT e.occurred_on FROM playthrough_events e
        WHERE e.playthrough_id = p.id AND e.kind IN ('started', 'replayed')) AS started_on,
       (SELECT e.occurred_on FROM playthrough_events e
        WHERE e.playthrough_id = p.id AND e.kind NOT IN ('completed', 'platinum', 'hundred_percent')
        ORDER BY e.id DESC LIMIT 1) AS changed_on
FROM playthroughs p
JOIN library_entries l ON l.id = p.library_entry_id
WHERE l.user_id = @user_id AND l.game_id = @game_id
ORDER BY p.id;

-- name: SetPlaythroughStatus :exec
UPDATE playthroughs SET status = @status WHERE id = @id;

-- name: CreatePlaythroughEvent :one
INSERT INTO playthrough_events (playthrough_id, kind, occurred_on, reason, recorded_at)
VALUES (@playthrough_id, @kind, @occurred_on, @reason, @now)
RETURNING id;
