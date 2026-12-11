-- Where Marquee Player keeps the files: "" in the device's own memory,
-- "external" on a USB stick or SD card when it sees one.
ALTER TABLE devices ADD COLUMN storage TEXT NOT NULL DEFAULT '';
