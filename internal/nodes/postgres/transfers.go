package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

var _ nodes.TransferStore = (*Store)(nil)

// SaveTransfer inserts or updates a persisted transfer record in node_transfers.
func (s *Store) SaveTransfer(ctx context.Context, r nodes.TransferRecord) error {
	now := time.Now().UTC()
	createdAt := r.CreatedAt.UTC()
	if r.CreatedAt.IsZero() {
		createdAt = now
	}
	updatedAt := r.UpdatedAt.UTC()
	if r.UpdatedAt.IsZero() {
		updatedAt = now
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO node_transfers (id, source_node, source_path, dest_node, dest_path, overwrite, recursive, state, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (id) DO UPDATE SET
			source_node = EXCLUDED.source_node,
			source_path = EXCLUDED.source_path,
			dest_node = EXCLUDED.dest_node,
			dest_path = EXCLUDED.dest_path,
			overwrite = EXCLUDED.overwrite,
			recursive = EXCLUDED.recursive,
			state = EXCLUDED.state,
			updated_at = EXCLUDED.updated_at`,
		r.ID, r.SourceNode.String(), r.SourcePath, r.DestNode.String(), r.DestPath, r.Overwrite, r.Recursive, r.State, createdAt, updatedAt)
	return err
}

// UpdateTransferState sets the lifecycle state and updated_at timestamp of transfer id.
func (s *Store) UpdateTransferState(ctx context.Context, id, state string, updatedAt time.Time) error {
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	} else {
		updatedAt = updatedAt.UTC()
	}
	_, err := s.pool.Exec(ctx, `UPDATE node_transfers SET state = $2, updated_at = $3 WHERE id = $1`, id, state, updatedAt)
	return err
}

// ListRunningTransfers returns all persisted non-terminal transfers (running or waiting), oldest first.
func (s *Store) ListRunningTransfers(ctx context.Context) ([]nodes.TransferRecord, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, source_node, source_path, dest_node, dest_path, overwrite, recursive, state, created_at, updated_at
		FROM node_transfers WHERE state IN ('running', 'waiting') ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	var out []nodes.TransferRecord
	var id, rawSrc, srcPath, rawDst, dstPath, state string
	var overwrite, recursive bool
	var createdAt, updatedAt time.Time
	_, err = pgx.ForEachRow(rows, []any{&id, &rawSrc, &srcPath, &rawDst, &dstPath, &overwrite, &recursive, &state, &createdAt, &updatedAt}, func() error {
		src, err := nodes.ParseName(rawSrc)
		if err != nil {
			return err
		}
		dst, err := nodes.ParseName(rawDst)
		if err != nil {
			return err
		}
		out = append(out, nodes.TransferRecord{
			ID:         id,
			SourceNode: src,
			SourcePath: srcPath,
			DestNode:   dst,
			DestPath:   dstPath,
			Overwrite:  overwrite,
			Recursive:  recursive,
			State:      state,
			CreatedAt:  createdAt,
			UpdatedAt:  updatedAt,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
