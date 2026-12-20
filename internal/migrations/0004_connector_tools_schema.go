package migrations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pressly/goose/v3"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// connectorToolsSchema deletes the tools kept by earlier versions whose input schema no engine takes: a tool that
// tools.ObjectSchema refuses stops every step of an engine that uses the bridge. A deleted tool comes back when its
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
		if !tools.ObjectSchema(json.RawMessage(schema)) {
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
