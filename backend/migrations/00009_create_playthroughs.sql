-- +goose Up
CREATE TABLE playthroughs (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    library_entry_id BIGINT      NOT NULL REFERENCES library_entries (id),
    status           TEXT        NOT NULL CHECK (status IN ('playing', 'paused', 'abandoned', 'finished')),
    created_at       TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX playthroughs_one_open_idx
    ON playthroughs (library_entry_id) WHERE status IN ('playing', 'paused');

-- What happened in each playthrough. The current status is in playthroughs.
CREATE TABLE playthrough_events (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    playthrough_id BIGINT      NOT NULL REFERENCES playthroughs (id),
    kind           TEXT        NOT NULL CHECK (kind IN ('started', 'replayed', 'paused', 'abandoned', 'finished', 'resumed')),
    -- The user's day it happened, null when unknown.
    occurred_on    DATE,
    reason         TEXT,
    recorded_at    TIMESTAMPTZ NOT NULL,
    CONSTRAINT playthrough_events_reason_only_when_it_applies CHECK (reason IS NULL OR kind IN ('paused', 'abandoned', 'resumed'))
);

CREATE INDEX playthrough_events_playthrough_id_idx ON playthrough_events (playthrough_id);

-- +goose Down
DROP TABLE playthrough_events;
DROP TABLE playthroughs;
