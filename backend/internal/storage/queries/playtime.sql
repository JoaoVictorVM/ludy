-- name: CreatePlaySession :one
INSERT INTO play_sessions (playthrough_id, duration_seconds, occurred_on, recorded_at)
VALUES (@playthrough_id, @duration_seconds, @occurred_on, @now)
RETURNING id;

-- name: CreatePlaytimeTotal :one
INSERT INTO playtime_totals (playthrough_id, duration_seconds, occurred_on, recorded_at)
VALUES (@playthrough_id, @duration_seconds, @occurred_on, @now)
RETURNING id;

-- name: ListPlaySessions :many
SELECT * FROM play_sessions WHERE playthrough_id = @playthrough_id ORDER BY id;

-- name: ListPlaytimeTotals :many
SELECT * FROM playtime_totals WHERE playthrough_id = @playthrough_id ORDER BY id;
