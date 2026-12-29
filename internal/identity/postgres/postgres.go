// Package postgres keeps the people Duq knows in the tables users and channel_accounts of Postgres.
package postgres

import (
	"context"
	"errors"
	"strings"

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
	err := i.pool.QueryRow(ctx, `SELECT u.id::text, u.owner, u.language, u.voiceprint FROM channel_accounts a JOIN users u ON u.id = a.user_id
		WHERE a.channel = $1 AND a.external_id = $2`, channel, externalID).Scan(&user.ID, &user.Owner, &user.Language, &user.Voiceprint)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return identity.User{}, false, nil
	case err != nil:
		return identity.User{}, false, err
	}
	return user, true, nil
}

// Owner returns the owner, its accounts ordered by channel, and whether there is an owner, in one query: an owner
// without accounts is one row whose account columns are null.
func (i *Identity) Owner(ctx context.Context) (identity.User, []identity.Account, bool, error) {
	rows, err := i.pool.Query(ctx, `SELECT u.id::text, u.language, u.voiceprint, a.channel, a.external_id, a.address FROM users u
		LEFT JOIN channel_accounts a ON a.user_id = u.id WHERE u.owner ORDER BY a.channel`)
	if err != nil {
		return identity.User{}, nil, false, err
	}
	owner := identity.User{Owner: true}
	var accounts []identity.Account
	var channel, externalID, address *string
	_, err = pgx.ForEachRow(rows, []any{&owner.ID, &owner.Language, &owner.Voiceprint, &channel, &externalID, &address}, func() error {
		if channel != nil {
			accounts = append(accounts, identity.Account{Channel: *channel, ExternalID: *externalID, Address: *address})
		}
		return nil
	})
	if err != nil || owner.ID == "" {
		return identity.User{}, nil, false, err
	}
	return owner, accounts, true, nil
}

// PairOwner makes the account the owner's in one transaction. It locks the owner's row, or creates the owner when
// there is none; a concurrent creation of a second owner fails on the index users_one_owner. It removes the owner's
// other accounts of the channel, and inserts the account or gives an existing one its address and the owner.
func (i *Identity) PairOwner(ctx context.Context, account identity.Account) error {
	return pgx.BeginFunc(ctx, i.pool, func(tx pgx.Tx) error {
		var ownerID string
		err := tx.QueryRow(ctx, `SELECT id::text FROM users WHERE owner FOR UPDATE`).Scan(&ownerID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `INSERT INTO users (owner) VALUES (true) RETURNING id::text`).Scan(&ownerID)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM channel_accounts WHERE user_id = $1 AND channel = $2 AND external_id <> $3`,
			ownerID, account.Channel, account.ExternalID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO channel_accounts (channel, external_id, address, user_id) VALUES ($1, $2, $3, $4)
			ON CONFLICT (channel, external_id) DO UPDATE SET address = EXCLUDED.address, user_id = EXCLUDED.user_id`,
			account.Channel, account.ExternalID, account.Address, ownerID)
		return err
	})
}

// SetLanguage sets the stored language tag of userID when trimmed language is non-empty.
func (i *Identity) SetLanguage(ctx context.Context, userID, language string) error {
	lang := strings.TrimSpace(language)
	if lang == "" {
		return nil
	}
	_, err := i.pool.Exec(ctx, `UPDATE users SET language = $2 WHERE id = $1::uuid`, userID, lang)
	return err
}

// SetVoiceprint sets (or clears when empty) the stored speaker voiceprint of userID.
func (i *Identity) SetVoiceprint(ctx context.Context, userID string, voiceprint []byte) error {
	if voiceprint == nil {
		voiceprint = []byte{}
	}
	_, err := i.pool.Exec(ctx, `UPDATE users SET voiceprint = $2 WHERE id = $1::uuid`, userID, voiceprint)
	return err
}
