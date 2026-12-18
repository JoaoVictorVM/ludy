-- +goose Up
CREATE TABLE games (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source              TEXT        NOT NULL CHECK (source IN ('igdb', 'manual')),
    igdb_id             BIGINT      UNIQUE,
    title               TEXT        NOT NULL,
    description         TEXT,
    cover_url           TEXT,
    release_year        INTEGER,
    genres              JSONB,
    themes              JSONB,
    platforms           JSONB,
    metadata_updated_at TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL,
    CONSTRAINT games_igdb_id_matches_source CHECK ((source = 'igdb') = (igdb_id IS NOT NULL)),
    -- A manual game holds only what the user typed.
    CONSTRAINT games_manual_without_catalog_data CHECK (
        source = 'igdb'
        OR num_nonnulls(description, cover_url, release_year, genres, themes, platforms, metadata_updated_at) = 0
    )
);

CREATE TABLE library_entries (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id),
    game_id    BIGINT      NOT NULL REFERENCES games (id),
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE (user_id, game_id)
);

CREATE TABLE play_later_entries (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    library_entry_id BIGINT      NOT NULL REFERENCES library_entries (id),
    status           TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'resolved', 'canceled')),
    created_at       TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX play_later_entries_one_active_idx
    ON play_later_entries (library_entry_id) WHERE status = 'active';

-- What each interaction changed: the source of summaries and of undoing.
CREATE TABLE operations (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id),
    -- The Telegram update, message or tap, that caused the change.
    update_id  BIGINT      NOT NULL,
    kind       TEXT        NOT NULL,
    -- ID of the row changed, in the table the kind implies.
    target_id  BIGINT      NOT NULL,
    data       JSONB       NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX operations_update_id_idx ON operations (update_id);

-- +goose Down
DROP TABLE operations;
DROP TABLE play_later_entries;
DROP TABLE library_entries;
DROP TABLE games;
