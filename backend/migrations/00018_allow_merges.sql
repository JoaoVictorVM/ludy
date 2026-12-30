-- +goose Up
-- A merge moves the records of a manual game to the entry of a game of the
-- catalog and removes the manual one, once the user approves it.
ALTER TABLE pending_actions
    DROP CONSTRAINT pending_actions_operation_check,
    ADD CONSTRAINT pending_actions_operation_check CHECK (operation IN ('deletion', 'reversal', 'merge'));

-- +goose Down
DELETE FROM pending_actions WHERE operation = 'merge';
ALTER TABLE pending_actions
    DROP CONSTRAINT pending_actions_operation_check,
    ADD CONSTRAINT pending_actions_operation_check CHECK (operation IN ('deletion', 'reversal'));
