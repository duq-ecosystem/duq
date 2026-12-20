package migrations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pressly/goose/v3"
)

// connectorToolsSchema deletes the tools kept by earlier versions whose input schema no engine takes: a tool that
// schemaTaken refuses stops every step of an engine that uses the bridge. A deleted tool comes back when its
// connector is refreshed, so the migration has no down.
func connectorToolsSchema() *goose.Migration {
	return goose.NewGoMigration(4, &goose.GoFunc{RunTx: deleteToolsNoEngineTakes}, &goose.GoFunc{Mode: goose.TransactionEnabled})
}

func deleteToolsNoEngineTakes(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT connector, position, input_schema::text FROM connector_tools`)
	if err != nil {
		return fmt.Errorf("read the kept tools: %w", err)
	}
	type tool struct {
		connector string
		position  int
	}
	var refused []tool
	for rows.Next() {
		var t tool
		var schema string
		if err := rows.Scan(&t.connector, &t.position, &schema); err != nil {
			return errors.Join(fmt.Errorf("read a kept tool: %w", err), rows.Close())
		}
		if !schemaTaken(json.RawMessage(schema)) {
			refused = append(refused, t)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("read the kept tools: %w", err)
	}
	for _, t := range refused {
		if _, err := tx.ExecContext(ctx, `DELETE FROM connector_tools WHERE connector = $1 AND position = $2`,
			t.connector, t.position); err != nil {
			return fmt.Errorf("delete the tool at %d of %s: %w", t.position, t.connector, err)
		}
	}
	return nil
}

// schemaTaken is the rule of the input schema every engine takes as of this migration, a copy frozen with it so that
// a later rule does not change what it deleted: a JSON object whose type is "object", that holds no "x-mcp-header"
// key at any depth, and that nests no deeper than 1000 levels, the depth go-sdk v1.9.1 parses.
func schemaTaken(schema json.RawMessage) bool {
	var object map[string]any
	return json.Unmarshal(schema, &object) == nil && object["type"] == "object" && schemaFits(object, 1)
}

// schemaFits reports whether the JSON value v, at the depth level, holds no "x-mcp-header" key and nests no deeper
// than 1000 levels.
func schemaFits(v any, level int) bool {
	const deepest = 1000
	switch v := v.(type) {
	case map[string]any:
		if _, ok := v["x-mcp-header"]; ok || level > deepest {
			return false
		}
		for _, e := range v {
			if !schemaFits(e, level+1) {
				return false
			}
		}
	case []any:
		if level > deepest {
			return false
		}
		for _, e := range v {
			if !schemaFits(e, level+1) {
				return false
			}
		}
	}
	return true
}
