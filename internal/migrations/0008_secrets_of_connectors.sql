-- +goose Up
-- A secret of a connector is of its connector: the reference deletes it with the connector, in the statement that
-- removes the connector, and refuses one of a connector that is not kept. connector is the identity in the name of a
-- secret of the kinds connector and oauth, and null for every other secret. The secrets of the kept connectors stay
-- under their names and sealings; one of those kinds whose connector is not kept is deleted, as the reference allows
-- none.
DELETE FROM secrets s WHERE split_part(s.name, '/', 1) IN ('connector', 'oauth')
    AND NOT EXISTS (SELECT FROM connectors c WHERE c.id = split_part(s.name, '/', 2));

ALTER TABLE secrets ADD COLUMN connector text REFERENCES connectors (id) ON DELETE CASCADE;

UPDATE secrets SET connector = split_part(name, '/', 2) WHERE split_part(name, '/', 1) IN ('connector', 'oauth');
