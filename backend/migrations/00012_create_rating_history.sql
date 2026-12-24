-- +goose Up
-- Every rating given to each playthrough. The latest row is the current one.
CREATE TABLE rating_history (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    playthrough_id BIGINT      NOT NULL REFERENCES playthroughs (id),
    -- Without a scale, which would round a wrong value into a right one.
    rating         NUMERIC     NOT NULL CHECK (rating BETWEEN 0 AND 10 AND rating % 0.5 = 0),
    recorded_at    TIMESTAMPTZ NOT NULL
);

CREATE INDEX rating_history_playthrough_id_idx ON rating_history (playthrough_id);

-- +goose Down
DROP TABLE rating_history;
