package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/duq-ecosystem/duq/internal/identity"
)

var _ identity.Allowlist = (*Identity)(nil)

const chatPolicyColumns = `channel, address, parent_address, kind, status, title, sender_id, require_mention, prompt, pending_text, updated_at`

// ResolveChat returns the stored policy for (channel, address) and whether one exists.
func (i *Identity) ResolveChat(ctx context.Context, channel, address string) (identity.ChatPolicy, bool, error) {
	row := i.pool.QueryRow(ctx, `SELECT `+chatPolicyColumns+` FROM chat_policies WHERE channel = $1 AND address = $2`, channel, address)
	policy, err := scanChatPolicy(row)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return identity.ChatPolicy{}, false, nil
	case err != nil:
		return identity.ChatPolicy{}, false, err
	}
	return policy, true, nil
}

// PutChat validates and inserts or replaces the stored policy for (policy.Channel, policy.Address).
func (i *Identity) PutChat(ctx context.Context, policy identity.ChatPolicy) error {
	if err := identity.ValidateChatPolicy(policy); err != nil {
		return err
	}
	var updatedAt *time.Time
	if !policy.UpdatedAt.IsZero() {
		u := policy.UpdatedAt.UTC()
		updatedAt = &u
	}
	_, err := i.pool.Exec(ctx, `INSERT INTO chat_policies (
			channel, address, parent_address, kind, status, title, sender_id, require_mention, prompt, pending_text, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, COALESCE($11, now())
		)
		ON CONFLICT (channel, address) DO UPDATE SET
			parent_address = EXCLUDED.parent_address,
			kind = EXCLUDED.kind,
			status = EXCLUDED.status,
			title = EXCLUDED.title,
			sender_id = EXCLUDED.sender_id,
			require_mention = EXCLUDED.require_mention,
			prompt = EXCLUDED.prompt,
			pending_text = EXCLUDED.pending_text,
			updated_at = COALESCE($11, now())`,
		policy.Channel, policy.Address, policy.ParentAddress, string(policy.Kind), string(policy.Status),
		policy.Title, policy.SenderID, policy.RequireMention, policy.Prompt, policy.PendingText, updatedAt,
	)
	return err
}

// DeleteChat removes any stored policy for (channel, address).
func (i *Identity) DeleteChat(ctx context.Context, channel, address string) error {
	_, err := i.pool.Exec(ctx, `DELETE FROM chat_policies WHERE channel = $1 AND address = $2`, channel, address)
	return err
}

// ListChats returns stored policies ordered by (channel, address), filtered to channel when non-empty.
func (i *Identity) ListChats(ctx context.Context, channel string) ([]identity.ChatPolicy, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if channel == "" {
		rows, err = i.pool.Query(ctx, `SELECT `+chatPolicyColumns+` FROM chat_policies ORDER BY channel, address`)
	} else {
		rows, err = i.pool.Query(ctx, `SELECT `+chatPolicyColumns+` FROM chat_policies WHERE channel = $1 ORDER BY channel, address`, channel)
	}
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (identity.ChatPolicy, error) {
		return scanChatPolicy(row)
	})
}

func scanChatPolicy(row pgx.Row) (identity.ChatPolicy, error) {
	var (
		policy identity.ChatPolicy
		kind   string
		status string
	)
	err := row.Scan(
		&policy.Channel,
		&policy.Address,
		&policy.ParentAddress,
		&kind,
		&status,
		&policy.Title,
		&policy.SenderID,
		&policy.RequireMention,
		&policy.Prompt,
		&policy.PendingText,
		&policy.UpdatedAt,
	)
	if err != nil {
		return identity.ChatPolicy{}, err
	}
	policy.Kind = identity.ChatKind(kind)
	policy.Status = identity.ChatStatus(status)
	policy.UpdatedAt = policy.UpdatedAt.UTC()
	return policy, nil
}
