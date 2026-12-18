-- +goose Up
CREATE TABLE game_completion_estimates (
    game_id          BIGINT      NOT NULL REFERENCES games (id),
    mode             TEXT        NOT NULL CHECK (mode IN ('story', 'story_and_extras', 'complete')),
    source           TEXT        NOT NULL CHECK (source IN ('igdb')),
    duration_seconds BIGINT      NOT NULL CHECK (duration_seconds > 0),
    -- How many players' times the source based its estimates of the game on.
    submissions      INTEGER,
    -- When the source last changed the estimate, not when it was obtained.
    updated_at       TIMESTAMPTZ,
    PRIMARY KEY (game_id, mode, source)
);

-- +goose Down
DROP TABLE game_completion_estimates;
