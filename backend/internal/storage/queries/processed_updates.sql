-- name: RecordProcessedUpdate :execrows
INSERT INTO processed_updates (update_id, received_at)
VALUES (@update_id, @received_at)
ON CONFLICT (update_id) DO NOTHING;
