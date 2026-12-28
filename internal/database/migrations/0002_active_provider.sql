-- +goose Up
-- The app had only ChatGPT before, so an account still signed in keeps translating.
INSERT OR IGNORE INTO settings (key, value)
SELECT 'active_provider', 'chatgpt'
WHERE EXISTS (
    SELECT 1
    FROM connections
    WHERE provider = 'chatgpt'
      AND json_extract(metadata, '$.signed_out') IS NOT 1
);
