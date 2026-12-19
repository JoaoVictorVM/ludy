-- +goose Up
ALTER TABLE playthrough_events
    DROP CONSTRAINT playthrough_events_kind_check,
    ADD CONSTRAINT playthrough_events_kind_check CHECK (kind IN (
        'started', 'replayed', 'paused', 'abandoned', 'finished', 'resumed',
        -- Milestones, which do not change the status.
        'completed', 'platinum', 'hundred_percent'
    ));

-- +goose Down
DELETE FROM playthrough_events WHERE kind IN ('completed', 'platinum', 'hundred_percent');
ALTER TABLE playthrough_events
    DROP CONSTRAINT playthrough_events_kind_check,
    ADD CONSTRAINT playthrough_events_kind_check CHECK (kind IN ('started', 'replayed', 'paused', 'abandoned', 'finished', 'resumed'));
