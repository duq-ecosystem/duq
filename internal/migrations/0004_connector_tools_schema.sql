-- +goose Up
-- A tool whose input schema no engine takes stops every step of an engine that uses the bridge: the schema is not a
-- JSON object of the type object, or it holds the keyword x-mcp-header, which the bridge's SDK refuses.
DELETE FROM connector_tools
WHERE json_typeof(input_schema) <> 'object'
   OR (input_schema ->> 'type') IS DISTINCT FROM 'object'
   OR input_schema::text LIKE '%x-mcp-header%';

-- +goose Down
-- The deleted tools come back when their connector is refreshed.
SELECT 1;
