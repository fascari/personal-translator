-- +goose Up
-- AUTOINCREMENT, because an open window may still hold the id of a deleted entry.
CREATE TABLE history_entries (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at      INTEGER NOT NULL,
    operation       TEXT NOT NULL,
    source_language TEXT NOT NULL,
    target_language TEXT NOT NULL,
    tone            TEXT NOT NULL,
    profile         TEXT NOT NULL,
    provider        TEXT NOT NULL,
    model           TEXT NOT NULL,
    source          TEXT NOT NULL,
    result          TEXT NOT NULL
) STRICT;

CREATE VIRTUAL TABLE history_search USING fts5(
    source,
    result,
    content = 'history_entries',
    content_rowid = 'id',
    tokenize = 'unicode61 remove_diacritics 2'
);

-- Without this the index keeps the words of deleted entries.
INSERT INTO history_search (history_search, rank) VALUES ('secure-delete', 1);

-- +goose StatementBegin
CREATE TRIGGER history_entries_insert AFTER INSERT ON history_entries BEGIN
    INSERT INTO history_search (rowid, source, result) VALUES (new.id, new.source, new.result);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER history_entries_delete AFTER DELETE ON history_entries BEGIN
    INSERT INTO history_search (history_search, rowid, source, result)
    VALUES ('delete', old.id, old.source, old.result);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER history_entries_update AFTER UPDATE OF source, result ON history_entries BEGIN
    INSERT INTO history_search (history_search, rowid, source, result)
    VALUES ('delete', old.id, old.source, old.result);
    INSERT INTO history_search (rowid, source, result) VALUES (new.id, new.source, new.result);
END;
-- +goose StatementEnd
