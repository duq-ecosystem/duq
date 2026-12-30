package client

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	clientv1 "github.com/duq-ecosystem/duq/internal/gen/duq/client/v1"
)

// ErrSkillNotFound is returned when a requested skill does not exist.
var ErrSkillNotFound = errors.New("skill not found")

// ErrInvalidSkill is returned when a skill definition or name fails validation.
var ErrInvalidSkill = errors.New("invalid skill")

// SkillSummary describes one saved skill without its full body.
type SkillSummary struct {
	Name        string
	Description string
	References  []string
	CreatedAt   string
	UpdatedAt   string
}

// Skill describes one complete declarative skill including SKILL.md content and references.
type Skill struct {
	Name        string
	Description string
	Content     string
	References  map[string]string
	CreatedAt   string
	UpdatedAt   string
}

// SkillActions are the CRUD actions over saved declarative skills.
type SkillActions interface {
	List(ctx context.Context) ([]SkillSummary, error)
	Get(ctx context.Context, name string) (Skill, error)
	Save(ctx context.Context, s Skill) (Skill, error)
	Delete(ctx context.Context, name string) (bool, error)
}

// WithSkills wires the SkillActions handler for ClientService skill RPCs.
func WithSkills(sk SkillActions) Option {
	return func(s *service) { s.skills = sk }
}

func (s *service) ListSkills(ctx context.Context, _ *connect.Request[clientv1.ListSkillsRequest]) (*connect.Response[clientv1.ListSkillsResponse], error) {
	if s.skills == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("skill actions not configured"))
	}
	list, err := s.skills.List(ctx)
	if err != nil {
		return nil, toError(err)
	}
	out := make([]*clientv1.SkillSummary, 0, len(list))
	for _, item := range list {
		out = append(out, &clientv1.SkillSummary{
			Name:        item.Name,
			Description: item.Description,
			References:  item.References,
			CreatedAt:   item.CreatedAt,
			UpdatedAt:   item.UpdatedAt,
		})
	}
	return connect.NewResponse(&clientv1.ListSkillsResponse{Skills: out}), nil
}

func (s *service) GetSkill(ctx context.Context, req *connect.Request[clientv1.GetSkillRequest]) (*connect.Response[clientv1.GetSkillResponse], error) {
	if s.skills == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("skill actions not configured"))
	}
	sk, err := s.skills.Get(ctx, req.Msg.GetName())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.GetSkillResponse{Skill: toProtoSkill(sk)}), nil
}

func (s *service) SaveSkill(ctx context.Context, req *connect.Request[clientv1.SaveSkillRequest]) (*connect.Response[clientv1.SaveSkillResponse], error) {
	if s.skills == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("skill actions not configured"))
	}
	saved, err := s.skills.Save(ctx, Skill{
		Name:        req.Msg.GetName(),
		Description: req.Msg.GetDescription(),
		Content:     req.Msg.GetContent(),
		References:  req.Msg.GetReferences(),
	})
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.SaveSkillResponse{Skill: toProtoSkill(saved)}), nil
}

func (s *service) DeleteSkill(ctx context.Context, req *connect.Request[clientv1.DeleteSkillRequest]) (*connect.Response[clientv1.DeleteSkillResponse], error) {
	if s.skills == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("skill actions not configured"))
	}
	deleted, err := s.skills.Delete(ctx, req.Msg.GetName())
	if err != nil {
		return nil, toError(err)
	}
	return connect.NewResponse(&clientv1.DeleteSkillResponse{Deleted: deleted}), nil
}

func toProtoSkill(sk Skill) *clientv1.Skill {
	return &clientv1.Skill{
		Name:        sk.Name,
		Description: sk.Description,
		Content:     sk.Content,
		References:  sk.References,
		CreatedAt:   sk.CreatedAt,
		UpdatedAt:   sk.UpdatedAt,
	}
}
