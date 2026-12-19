-- +goose Up
-- The time played, told in two ways that are never added up blindly: see
-- docs/adr/0001-tempo-ancora-mais-sessoes.md.
CREATE TABLE play_sessions (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    playthrough_id   BIGINT      NOT NULL REFERENCES playthroughs (id),
    duration_seconds BIGINT      NOT NULL CHECK (duration_seconds > 0),
    -- The user's day, null when unknown. The day it was recorded then counts.
    occurred_on      DATE,
    recorded_at      TIMESTAMPTZ NOT NULL
);

CREATE INDEX play_sessions_playthrough_id_idx ON play_sessions (playthrough_id);

CREATE TABLE playtime_totals (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    playthrough_id   BIGINT      NOT NULL REFERENCES playthroughs (id),
    duration_seconds BIGINT      NOT NULL CHECK (duration_seconds > 0),
    -- The user's day, null when unknown. The day it was recorded then counts.
    occurred_on      DATE,
    recorded_at      TIMESTAMPTZ NOT NULL
);

CREATE INDEX playtime_totals_playthrough_id_idx ON playtime_totals (playthrough_id);

-- +goose Down
DROP TABLE playtime_totals;
DROP TABLE play_sessions;
