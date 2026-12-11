-- A pending device the operator took off the list: the player is still on
-- and checking in, so the row stays and its code still pairs it.
ALTER TABLE devices ADD COLUMN dismissed INTEGER NOT NULL DEFAULT 0;
