-- Fonts a client uploaded for its brand (TTF/OTF with Cyrillic): the boards,
-- videos from pictures and emergency messages draw with them. Brand and
-- recipes name one as "f:<id>"; the file is a blob in media storage.
CREATE TABLE fonts (
    id         INTEGER PRIMARY KEY,
    client_id  INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    sha256     TEXT NOT NULL,
    ext        TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE (client_id, sha256)
);
