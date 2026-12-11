-- A new version of a file being processed: once ready, its content takes
-- the place of the file it replaces, so the campaigns keep pointing at the
-- same item. Deleting the old file first leaves the new one as a file of
-- its own.
ALTER TABLE media ADD COLUMN replaces INTEGER REFERENCES media(id) ON DELETE SET NULL;
