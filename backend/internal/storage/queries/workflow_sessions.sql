-- name: CreateWorkflowSession :one
INSERT INTO workflow_sessions (user_id, step, state, expires_at)
VALUES (@user_id, @step, @state, @expires_at)
RETURNING id;

-- name: GetWorkflowSession :one
SELECT * FROM workflow_sessions WHERE user_id = @user_id AND expires_at > @now;

-- name: UpdateWorkflowSession :exec
UPDATE workflow_sessions
SET step = @step, state = @state, expires_at = @expires_at
WHERE id = @id;

-- name: DeleteWorkflowSession :exec
DELETE FROM workflow_sessions WHERE user_id = @user_id;

-- name: DeleteWorkflowSessionAboutGame :exec
-- Deletes the workflow in progress if it is about the game or offers it.
DELETE FROM workflow_sessions
WHERE user_id = @user_id
  AND (state -> 'game' -> 'id' = to_jsonb(@game_id::bigint)
       OR state -> 'options' @> jsonb_build_array(jsonb_build_object('id', @game_id::bigint)));
