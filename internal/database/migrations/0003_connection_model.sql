-- +goose Up
-- Empty means the default of the provider, which can change as models come and go.
ALTER TABLE connections ADD COLUMN model TEXT NOT NULL DEFAULT '';
