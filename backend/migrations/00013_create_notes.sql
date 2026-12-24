-- +goose Up
-- What the user wrote about a game or, when playthrough_id is set, about one of
-- its playthroughs.
CREATE TABLE notes (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    library_entry_id BIGINT      NOT NULL REFERENCES library_entries (id),
    playthrough_id   BIGINT      REFERENCES playthroughs (id),
    text             TEXT        NOT NULL,
    recorded_at      TIMESTAMPTZ NOT NULL
);

CREATE INDEX notes_library_entry_id_idx ON notes (library_entry_id);

-- +goose Down
DROP TABLE notes;
