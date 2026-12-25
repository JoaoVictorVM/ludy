-- +goose Up
ALTER TABLE game_accesses
    -- The user's day the access ended, null while it is active.
    ADD COLUMN ended_on DATE,
    ADD CONSTRAINT game_accesses_ended_on_only_when_ended CHECK (status = 'ended' OR ended_on IS NULL);

-- +goose Down
ALTER TABLE game_accesses
    DROP CONSTRAINT game_accesses_ended_on_only_when_ended,
    DROP COLUMN ended_on;
