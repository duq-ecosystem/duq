// Package postgres persists procedural skills in the skills table of Postgres.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/skills"
)

// Store implements skills.Store on Postgres.
type Store struct {
	pool *pgxpool.Pool
}

var _ skills.Store = (*Store)(nil)

// New returns a Store backed by pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Save validates, normalizes, and upserts s in skills, preserving created_at on conflict.
func (s *Store) Save(ctx context.Context, sk skills.Skill) (skills.Skill, error) {
	prepared, err := skills.Prepare(sk, time.Now().UTC())
	if err != nil {
		return skills.Skill{}, err
	}
	refsPayload := prepared.References
	if refsPayload == nil {
		refsPayload = map[string]string{}
	}
	refsJSON, err := json.Marshal(refsPayload)
	if err != nil {
		return skills.Skill{}, err
	}

	row := s.pool.QueryRow(ctx, `INSERT INTO skills (
			name, description, content, references_json, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4::jsonb, $5, $6
		) ON CONFLICT (name) DO UPDATE SET
			description = EXCLUDED.description,
			content = EXCLUDED.content,
			references_json = EXCLUDED.references_json,
			updated_at = EXCLUDED.updated_at
		RETURNING name, description, content, references_json, created_at, updated_at`,
		prepared.Name, prepared.Description, prepared.Content, refsJSON, prepared.CreatedAt, prepared.UpdatedAt,
	)
	return scanSkill(row)
}

// Get returns the skill named name or skills.ErrNotFound.
func (s *Store) Get(ctx context.Context, name string) (skills.Skill, error) {
	key := strings.TrimSpace(name)
	if key == "" {
		return skills.Skill{}, fmt.Errorf("%w: %q", skills.ErrNotFound, key)
	}
	row := s.pool.QueryRow(ctx, `SELECT name, description, content, references_json, created_at, updated_at
		FROM skills WHERE name = $1`, key)
	sk, err := scanSkill(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return skills.Skill{}, fmt.Errorf("%w: %q", skills.ErrNotFound, key)
	}
	if err != nil {
		return skills.Skill{}, err
	}
	return sk, nil
}

// List returns summaries of all stored skills ordered ascending by name.
func (s *Store) List(ctx context.Context) ([]skills.Summary, error) {
	rows, err := s.pool.Query(ctx, `SELECT name, description, references_json, created_at, updated_at
		FROM skills ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []skills.Summary{}
	for rows.Next() {
		item, err := scanSummary(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Delete removes name and reports whether a row was deleted.
func (s *Store) Delete(ctx context.Context, name string) (bool, error) {
	key := strings.TrimSpace(name)
	if key == "" {
		return false, nil
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM skills WHERE name = $1`, key)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func scanSkill(row pgx.Row) (skills.Skill, error) {
	var sk skills.Skill
	var refsRaw []byte
	err := row.Scan(&sk.Name, &sk.Description, &sk.Content, &refsRaw, &sk.CreatedAt, &sk.UpdatedAt)
	if err != nil {
		return skills.Skill{}, err
	}
	refs, err := unmarshalRefs(refsRaw)
	if err != nil {
		return skills.Skill{}, err
	}
	sk.References = refs
	sk.CreatedAt = sk.CreatedAt.UTC()
	sk.UpdatedAt = sk.UpdatedAt.UTC()
	return sk, nil
}

func scanSummary(row pgx.Row) (skills.Summary, error) {
	var sum skills.Summary
	var refsRaw []byte
	err := row.Scan(&sum.Name, &sum.Description, &refsRaw, &sum.CreatedAt, &sum.UpdatedAt)
	if err != nil {
		return skills.Summary{}, err
	}
	refsMap, err := unmarshalRefs(refsRaw)
	if err != nil {
		return skills.Summary{}, err
	}
	if len(refsMap) > 0 {
		sum.References = make([]string, 0, len(refsMap))
		for k := range refsMap {
			sum.References = append(sum.References, k)
		}
		slices.Sort(sum.References)
	}
	sum.CreatedAt = sum.CreatedAt.UTC()
	sum.UpdatedAt = sum.UpdatedAt.UTC()
	return sum, nil
}

func unmarshalRefs(raw []byte) (map[string]string, error) {
	var empty map[string]string
	if len(raw) == 0 {
		return empty, nil
	}
	var refs map[string]string
	if err := json.Unmarshal(raw, &refs); err != nil {
		return empty, err
	}
	if len(refs) == 0 {
		return empty, nil
	}
	return refs, nil
}
