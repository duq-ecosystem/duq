// Package postgres keeps the people Duq knows in the tables users and channel_accounts of Postgres.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/identity"
)

// Identity keeps the users and their accounts.
type Identity struct {
	pool *pgxpool.Pool
}

var _ identity.Identity = (*Identity)(nil)

// New returns the identity in the database of pool.
func New(pool *pgxpool.Pool) *Identity {
	return &Identity{pool: pool}
}

// Resolve returns the user of the account, and whether there is one.
func (i *Identity) Resolve(ctx context.Context, channel, externalID string) (identity.User, bool, error) {
	var user identity.User
	err := i.pool.QueryRow(ctx, `SELECT u.id::text, u.owner FROM channel_accounts a JOIN users u ON u.id = a.user_id
		WHERE a.channel = $1 AND a.external_id = $2`, channel, externalID).Scan(&user.ID, &user.Owner)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return identity.User{}, false, nil
	case err != nil:
		return identity.User{}, false, err
	}
	return user, true, nil
}

// Owner returns the owner, its accounts ordered by channel, and whether there is an owner.
func (i *Identity) Owner(ctx context.Context) (identity.User, []identity.Account, bool, error) {
	owner := identity.User{Owner: true}
	err := i.pool.QueryRow(ctx, `SELECT id::text FROM users WHERE owner`).Scan(&owner.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return identity.User{}, nil, false, nil
	case err != nil:
		return identity.User{}, nil, false, err
	}
	rows, err := i.pool.Query(ctx, `SELECT channel, external_id, address FROM channel_accounts
		WHERE user_id = $1 ORDER BY channel`, owner.ID)
	if err != nil {
		return identity.User{}, nil, false, err
	}
	accounts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (identity.Account, error) {
		var a identity.Account
		err := row.Scan(&a.Channel, &a.ExternalID, &a.Address)
		return a, err
	})
	if err != nil {
		return identity.User{}, nil, false, err
	}
	return owner, accounts, true, nil
}

// PairOwner makes the account the owner's in one transaction. It locks the owner's row, or creates the owner when
// there is none; a concurrent creation of a second owner fails on the index users_one_owner. It removes the owner's
// other accounts of the channel, and inserts the account or gives an existing one its address and the owner.
func (i *Identity) PairOwner(ctx context.Context, account identity.Account) (identity.User, error) {
	owner := identity.User{Owner: true}
	err := pgx.BeginFunc(ctx, i.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id::text FROM users WHERE owner FOR UPDATE`).Scan(&owner.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `INSERT INTO users (owner) VALUES (true) RETURNING id::text`).Scan(&owner.ID)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM channel_accounts WHERE user_id = $1 AND channel = $2 AND external_id <> $3`,
			owner.ID, account.Channel, account.ExternalID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO channel_accounts (channel, external_id, address, user_id) VALUES ($1, $2, $3, $4)
			ON CONFLICT (channel, external_id) DO UPDATE SET address = EXCLUDED.address, user_id = EXCLUDED.user_id`,
			account.Channel, account.ExternalID, account.Address, owner.ID)
		return err
	})
	if err != nil {
		return identity.User{}, err
	}
	return owner, nil
}
