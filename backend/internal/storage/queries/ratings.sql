-- name: GetCurrentRating :one
-- Returns no row when the playthrough was never rated.
SELECT rating::float8 FROM rating_history WHERE playthrough_id = @playthrough_id ORDER BY id DESC LIMIT 1;

-- name: CreateRating :one
INSERT INTO rating_history (playthrough_id, rating, recorded_at)
VALUES (@playthrough_id, @rating::float8, @now)
RETURNING id;
