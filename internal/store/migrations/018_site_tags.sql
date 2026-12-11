-- Sites carry labels ("mall", "big hall") that campaigns can aim at across
-- divisions: a JSON array of strings.
ALTER TABLE nodes ADD COLUMN tags TEXT NOT NULL DEFAULT '[]';
