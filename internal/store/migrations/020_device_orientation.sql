-- How Marquee Player turns the picture: "" as Android has the screen,
-- "landscape"/"portrait" held that way, or "rotate90"/"rotate180"/"rotate270"
-- for a screen mounted turned (a TV on its side).
ALTER TABLE devices ADD COLUMN orientation TEXT NOT NULL DEFAULT '';
