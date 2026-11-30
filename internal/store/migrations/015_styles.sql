-- Saved looks for "Video from images" (transition, motion, text...), without
-- the pictures. Visible at their node and everything below it.
CREATE TABLE slideshow_styles (
    id         INTEGER PRIMARY KEY,
    node_id    INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    style      TEXT NOT NULL,
    created_by INTEGER REFERENCES users(id),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX slideshow_styles_node ON slideshow_styles(node_id);
