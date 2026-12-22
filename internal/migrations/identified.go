package migrations

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pressly/goose/v3"
)

// Reseal returns the value sealed holds under the name from, sealed under the name to.
type Reseal func(from, to string, sealed []byte) ([]byte, error)

// renamed is a secret of a connector kept before the migration: the name it has, the name of its connector's
// identity, and its sealed value.
type renamed struct {
	from, to string
	sealed   []byte
}

// identified returns the migration 6. It gives every connector its identity, connectors.id, a random UUID: a name is
// given again after a removal, and a write says by the identity which connector it was begun for. The secrets of a
// connector are named by it, so those of the connectors kept before are renamed from connector/<name> and
// oauth/<name>. A sealing is bound to the name of its row, which no statement of SQL can change: reseal seals each
// again under its new name, in the transaction of the migration. A secret of those kinds that no connector has, which
// a removal before this migration could leave, is deleted: from here on none is left.
func identified(reseal Reseal) *goose.Migration {
	return goose.NewGoMigration(6, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE connectors
			ADD COLUMN id text NOT NULL UNIQUE DEFAULT gen_random_uuid()::text`); err != nil {
			return err
		}
		secrets, err := kept(ctx, tx)
		if err != nil {
			return err
		}
		for _, s := range secrets {
			sealed, err := reseal(s.from, s.to, s.sealed)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE secrets SET name = $2, sealed = $3 WHERE name = $1`, s.from, s.to, sealed); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM secrets s WHERE split_part(s.name, '/', 1) IN ('connector', 'oauth')
			AND NOT EXISTS (SELECT FROM connectors c WHERE s.name = split_part(s.name, '/', 1) || '/' || c.id)`)
		return err
	}}, nil)
}

// kept returns the secrets of the connectors of tx, each with the name of its connector's identity.
func kept(ctx context.Context, tx *sql.Tx) (secrets []renamed, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT s.name, split_part(s.name, '/', 1) || '/' || c.id, s.sealed
		FROM secrets s JOIN connectors c ON s.name IN ('connector/' || c.name, 'oauth/' || c.name)`)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var s renamed
		if err := rows.Scan(&s.from, &s.to, &s.sealed); err != nil {
			return nil, err
		}
		secrets = append(secrets, s)
	}
	return secrets, rows.Err()
}
