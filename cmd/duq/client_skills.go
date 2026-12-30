package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/skills"
	skillstools "github.com/duq-ecosystem/duq/internal/skills/tools"
	"github.com/duq-ecosystem/duq/internal/tools"
)

func appendSkillTools(extra, externalExtra []tools.Tool, store skills.Store) ([]tools.Tool, []tools.Tool, error) {
	if store == nil {
		return extra, externalExtra, nil
	}
	allSkills, err := skillstools.Tools(store)
	if err != nil {
		return nil, nil, err
	}
	readOnlySkills, err := skillstools.ReadOnlyTools(store)
	if err != nil {
		return nil, nil, err
	}
	return append(extra, allSkills...), append(externalExtra, readOnlySkills...), nil
}

type clientSkills struct {
	store skills.Store
}

func newClientSkills(store skills.Store) client.SkillActions {
	if store == nil {
		return nil
	}
	return clientSkills{store: store}
}

func (c clientSkills) List(ctx context.Context) ([]client.SkillSummary, error) {
	list, err := c.store.List(ctx)
	if err != nil {
		return nil, mapSkillError(err)
	}
	out := make([]client.SkillSummary, len(list))
	for i, item := range list {
		out[i] = client.SkillSummary{
			Name:        item.Name,
			Description: item.Description,
			References:  item.References,
			CreatedAt:   item.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:   item.UpdatedAt.UTC().Format(time.RFC3339),
		}
	}
	return out, nil
}

func (c clientSkills) Get(ctx context.Context, name string) (client.Skill, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return client.Skill{}, fmt.Errorf("%w: skill name is required", client.ErrInvalidSkill)
	}
	sk, err := c.store.Get(ctx, trimmed)
	if err != nil {
		return client.Skill{}, mapSkillError(err)
	}
	return toClientSkill(sk), nil
}

func (c clientSkills) Save(ctx context.Context, s client.Skill) (client.Skill, error) {
	saved, err := c.store.Save(ctx, skills.Skill{
		Name:        s.Name,
		Description: s.Description,
		Content:     s.Content,
		References:  s.References,
	})
	if err != nil {
		return client.Skill{}, mapSkillError(err)
	}
	return toClientSkill(saved), nil
}

func (c clientSkills) Delete(ctx context.Context, name string) (bool, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false, fmt.Errorf("%w: skill name is required", client.ErrInvalidSkill)
	}
	deleted, err := c.store.Delete(ctx, trimmed)
	if err != nil {
		return false, mapSkillError(err)
	}
	if !deleted {
		return false, fmt.Errorf("%w: skill %q not found", client.ErrSkillNotFound, trimmed)
	}
	return true, nil
}

func toClientSkill(sk skills.Skill) client.Skill {
	return client.Skill{
		Name:        sk.Name,
		Description: sk.Description,
		Content:     sk.Content,
		References:  sk.References,
		CreatedAt:   sk.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   sk.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func mapSkillError(err error) error {
	switch {
	case errors.Is(err, skills.ErrInvalid):
		return fmt.Errorf("%w: %s", client.ErrInvalidSkill, err.Error())
	case errors.Is(err, skills.ErrNotFound):
		return fmt.Errorf("%w: %s", client.ErrSkillNotFound, err.Error())
	default:
		return err
	}
}
