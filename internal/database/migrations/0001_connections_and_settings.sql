-- +goose Up
-- IF NOT EXISTS, because databases from before goose already have these tables.
CREATE TABLE IF NOT EXISTS connections (
    id            TEXT PRIMARY KEY,
    provider      TEXT NOT NULL,
    external_id   TEXT NOT NULL,
    billing_class TEXT NOT NULL,
    label         TEXT NOT NULL,
    status        TEXT NOT NULL,
    metadata      TEXT NOT NULL DEFAULT '{}',
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    UNIQUE (provider, external_id)
) STRICT;

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;
