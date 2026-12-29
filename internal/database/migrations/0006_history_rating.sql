-- +goose Up
-- Empty means that the user did not rate the result.
ALTER TABLE history_entries ADD COLUMN rating TEXT NOT NULL DEFAULT '';
