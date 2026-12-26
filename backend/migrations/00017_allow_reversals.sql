-- +goose Up
-- A reversal undoes what the interaction with its update_id recorded in
-- operations. It shares the deadline, the message and the states of the actions
-- that wait for approval, but a tap runs it at once.
ALTER TABLE pending_actions
    DROP CONSTRAINT pending_actions_operation_check,
    ADD CONSTRAINT pending_actions_operation_check CHECK (operation IN ('deletion', 'reversal'));

-- +goose Down
DELETE FROM pending_actions WHERE operation = 'reversal';
ALTER TABLE pending_actions
    DROP CONSTRAINT pending_actions_operation_check,
    ADD CONSTRAINT pending_actions_operation_check CHECK (operation IN ('deletion'));
