-- When a device last got new content: the admin shows whether every screen has
-- what it should play.
ALTER TABLE devices ADD COLUMN served_at TEXT;

-- Devices used to register under their hardware's name, which clients saw; they
-- go by their player number now. Names someone gave them stay.
UPDATE devices SET name = 'PEG-' || upper(substr(uuid, 1, 8))
 WHERE uuid IS NOT NULL AND length(uuid) >= 8
   AND (name = '' OR (json_valid(info) AND name = trim(coalesce(json_extract(info, '$.manufacturer'), '') || ' ' ||
                                                     coalesce(json_extract(info, '$.model'), ''))));
