-- Labels on a screen ("Рецепция", "Тотем"), as on sites: a campaign aimed
-- at a label plays on every screen and site that carries it.
ALTER TABLE devices ADD COLUMN tags TEXT NOT NULL DEFAULT '[]';
