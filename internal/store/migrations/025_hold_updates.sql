-- Players under a node, or one screen, kept on the Marquee Player version
-- they have: the hub stops offering its own, so nobody has to confirm an
-- update on a screen without a mouse.
ALTER TABLE nodes ADD COLUMN hold_updates INTEGER NOT NULL DEFAULT 0;
ALTER TABLE devices ADD COLUMN hold_updates INTEGER NOT NULL DEFAULT 0;
