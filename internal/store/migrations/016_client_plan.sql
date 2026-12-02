-- What a client's own admins may do with its tree, by the deal with the hub
-- operator: add and remove divisions and sites (self_tree), and how many
-- sites the client may have (max_sites, 0 = no limit). Read on client nodes.
ALTER TABLE nodes ADD COLUMN self_tree INTEGER NOT NULL DEFAULT 1;
ALTER TABLE nodes ADD COLUMN max_sites INTEGER NOT NULL DEFAULT 0;
