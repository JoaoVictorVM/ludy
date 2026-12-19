-- +goose Up
-- The ways the user can play a game. What is null was not told.
CREATE TABLE game_accesses (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    library_entry_id BIGINT      NOT NULL REFERENCES library_entries (id),
    type             TEXT        NOT NULL CHECK (type IN ('owned', 'subscription', 'borrowed')),
    status           TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'ended')),
    platform         TEXT,
    -- The store or, for a subscription, the service.
    store            TEXT,
    format           TEXT        CHECK (format IN ('physical', 'digital')),
    lender           TEXT,
    due_on           DATE,
    created_at       TIMESTAMPTZ NOT NULL,
    CONSTRAINT game_accesses_loan_data_only_when_borrowed CHECK (type = 'borrowed' OR num_nonnulls(lender, due_on) = 0)
);

CREATE TABLE purchase_wishes (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    library_entry_id BIGINT      NOT NULL REFERENCES library_entries (id),
    status           TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'resolved', 'canceled')),
    platform         TEXT,
    store            TEXT,
    created_at       TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE purchase_wishes;
DROP TABLE game_accesses;
