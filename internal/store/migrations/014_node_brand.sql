-- A client's brand (logo, colours, font), per node, inherited by everything
-- below; JSON of admin.Brand. The editors offer it first.
CREATE TABLE node_brand (
    node_id    INTEGER PRIMARY KEY REFERENCES nodes(id) ON DELETE CASCADE,
    brand      TEXT NOT NULL,
    updated_by INTEGER REFERENCES users(id),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
