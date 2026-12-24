-- name: CreateNote :one
INSERT INTO notes (library_entry_id, playthrough_id, text, recorded_at)
VALUES (@library_entry_id, @playthrough_id, @text, @now)
RETURNING id;
