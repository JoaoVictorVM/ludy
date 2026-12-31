-- name: ListUserPlaythroughs :many
SELECT p.id, p.status FROM playthroughs p
JOIN library_entries l ON l.id = p.library_entry_id
WHERE l.user_id = @user_id
ORDER BY p.id;

-- name: CountCompletedPlaythroughs :many
-- The playthroughs completed in each year, the latest first. Each counts once, in
-- the year of its first known completion. The year is 0, the last, when unknown.
SELECT coalesce(extract(year FROM c.first_on), 0)::int AS year, count(*) AS playthroughs
FROM (
    SELECT min(e.occurred_on) AS first_on FROM playthrough_events e
    JOIN playthroughs p ON p.id = e.playthrough_id
    JOIN library_entries l ON l.id = p.library_entry_id
    WHERE l.user_id = @user_id AND e.kind = 'completed'
    GROUP BY p.id
) c
GROUP BY year
ORDER BY year DESC;

-- name: SummarizeRatings :one
-- How many playthroughs are rated and the average of their current ratings, 0
-- when there are none.
SELECT count(*) AS rated, coalesce(avg(r.rating), 0)::float8 AS average
FROM (
    SELECT DISTINCT ON (h.playthrough_id) h.rating FROM rating_history h
    JOIN playthroughs p ON p.id = h.playthrough_id
    JOIN library_entries l ON l.id = p.library_entry_id
    WHERE l.user_id = @user_id
    ORDER BY h.playthrough_id, h.id DESC
) r;
