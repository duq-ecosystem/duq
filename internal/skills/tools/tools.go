// Package tools provides static built-in core tools for managing declarative procedural skills.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/duq-ecosystem/duq/internal/skills"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

const (
	saveToolName   = "skill_save"
	listToolName   = "skill_list"
	readToolName   = "skill_read"
	deleteToolName = "skill_delete"
)

const (
	saveDescription = "Save or update a reusable multi-step procedural skill in Agent Skills format (SKILL.md + optional text references/, no executable scripts/). Owner confirms first via approval card: follow Solve -> Verify -> Distill and call skill_save on owner request (you may offer to save a repeated workflow); use trigger_create alone for one-step reminders."
	listDescription = "List all saved procedural skills (name, description, reference file paths, and timestamps)."
	readDescription = "Read a saved procedural skill's SKILL.md body (and list of reference files), or read one specific text file from its references/ when file is specified."
	delDescription  = "Permanently delete a saved procedural skill by name. Owner confirms first via approval card."
)

type saveArguments struct {
	Name        string            `json:"name" jsonschema:"Lowercase kebab-case skill slug (e.g. weekly-digest), at most 64 characters"`
	Description string            `json:"description,omitempty" jsonschema:"Single-line trigger description (<= 1024 chars) stating what the skill does and when to use it; synced with SKILL.md YAML frontmatter"`
	Content     string            `json:"content" jsonschema:"Markdown procedure body of SKILL.md (with optional YAML frontmatter); executable scripts/ are forbidden"`
	References  map[string]string `json:"references,omitempty" jsonschema:"Optional text reference files under references/<path> (replaces existing references on save; executable scripts/ are forbidden)"`
}

type listArguments struct{}

type readArguments struct {
	Name string `json:"name" jsonschema:"Name of the saved skill to read"`
	File string `json:"file,omitempty" jsonschema:"Optional reference file path (e.g. references/format.md or format.md) to read instead of SKILL.md"`
}

type deleteArguments struct {
	Name string `json:"name" jsonschema:"Name of the saved skill to delete"`
}

type listResponse struct {
	Skills []skills.Summary `json:"skills"`
}

type readSkillResponse struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Content     string    `json:"content"`
	References  []string  `json:"references,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type readFileResponse struct {
	Name    string `json:"name"`
	File    string `json:"file"`
	Content string `json:"content"`
}

type deleteResponse struct {
	Deleted bool   `json:"deleted"`
	Name    string `json:"name"`
}

// Tools returns all four static core skill management tools in order: skill_save, skill_list, skill_read, skill_delete.
func Tools(store skills.Store) ([]tools.Tool, error) {
	if store == nil {
		return nil, errors.New("skills tools: store is required")
	}
	saveTool, err := buildSaveTool(store)
	if err != nil {
		return nil, err
	}
	listTool, readTool, err := buildReadOnlyTools(store)
	if err != nil {
		return nil, err
	}
	deleteTool, err := buildDeleteTool(store)
	if err != nil {
		return nil, err
	}
	return []tools.Tool{saveTool, listTool, readTool, deleteTool}, nil
}

// ReadOnlyTools returns the two static read-only skill tools in order: skill_list, skill_read.
func ReadOnlyTools(store skills.Store) ([]tools.Tool, error) {
	if store == nil {
		return nil, errors.New("skills tools: store is required")
	}
	listTool, readTool, err := buildReadOnlyTools(store)
	if err != nil {
		return nil, err
	}
	return []tools.Tool{listTool, readTool}, nil
}

func buildSaveTool(store skills.Store) (tools.Tool, error) {
	schema, err := toolschema.For[saveArguments]()
	if err != nil {
		return tools.Tool{}, err
	}
	return tools.Tool{
		Name:         saveToolName,
		Description:  saveDescription,
		InputSchema:  schema,
		Consequences: true,
		Card:         cardSave(schema),
		Call:         callSave(store, schema),
	}, nil
}

func buildReadOnlyTools(store skills.Store) (listTool, readTool tools.Tool, err error) {
	listSchema, err := toolschema.For[listArguments](func(s *jsonschema.Schema) {
		s.AdditionalProperties = &jsonschema.Schema{Not: &jsonschema.Schema{}}
	})
	if err != nil {
		return tools.Tool{}, tools.Tool{}, err
	}
	readSchema, err := toolschema.For[readArguments]()
	if err != nil {
		return tools.Tool{}, tools.Tool{}, err
	}
	listTl := tools.Tool{
		Name:        listToolName,
		Description: listDescription,
		InputSchema: listSchema,
		Call:        callList(store, listSchema),
	}
	readTl := tools.Tool{
		Name:        readToolName,
		Description: readDescription,
		InputSchema: readSchema,
		Call:        callRead(store, readSchema),
	}
	return listTl, readTl, nil
}

func buildDeleteTool(store skills.Store) (tools.Tool, error) {
	schema, err := toolschema.For[deleteArguments]()
	if err != nil {
		return tools.Tool{}, err
	}
	return tools.Tool{
		Name:         deleteToolName,
		Description:  delDescription,
		InputSchema:  schema,
		Consequences: true,
		Card:         cardDelete(store, schema),
		Call:         callDelete(store, schema),
	}, nil
}

func cardSave(schema json.RawMessage) func(context.Context, json.RawMessage) (string, json.RawMessage, string, error) {
	return func(_ context.Context, raw json.RawMessage) (string, json.RawMessage, string, error) {
		var args saveArguments
		if wrong, err := decodeChecked(saveToolName, schema, raw, &args); err != nil || wrong != "" {
			return "", nil, wrong, err
		}
		prepared, err := skills.Prepare(skills.Skill{
			Name:        strings.TrimSpace(args.Name),
			Description: args.Description,
			Content:     args.Content,
			References:  args.References,
		}, time.Time{})
		if err != nil {
			return "", nil, saveToolName + ": " + err.Error(), nil //nolint:nilerr // invalid skill arguments are returned as a card refusal string.
		}
		frozen, err := json.Marshal(saveArguments{
			Name:        prepared.Name,
			Description: prepared.Description,
			Content:     prepared.Content,
			References:  prepared.References,
		})
		if err != nil {
			return "", nil, "", err
		}
		switch len(prepared.References) {
		case 0:
			return fmt.Sprintf("Save skill %q — %s", prepared.Name, prepared.Description), frozen, "", nil
		case 1:
			return fmt.Sprintf("Save skill %q (1 reference) — %s", prepared.Name, prepared.Description), frozen, "", nil
		default:
			return fmt.Sprintf("Save skill %q (%d references) — %s", prepared.Name, len(prepared.References), prepared.Description), frozen, "", nil
		}
	}
}

func cardDelete(store skills.Store, schema json.RawMessage) func(context.Context, json.RawMessage) (string, json.RawMessage, string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, json.RawMessage, string, error) {
		var args deleteArguments
		if wrong, err := decodeChecked(deleteToolName, schema, raw, &args); err != nil || wrong != "" {
			return "", nil, wrong, err
		}
		name := strings.TrimSpace(args.Name)
		if _, err := skills.Prepare(skills.Skill{Name: name, Description: "x", Content: "x"}, time.Time{}); err != nil {
			return "", nil, deleteToolName + ": " + err.Error(), nil //nolint:nilerr // invalid skill name is returned as a card refusal string.
		}
		if _, err := store.Get(ctx, name); err != nil {
			if errors.Is(err, skills.ErrNotFound) || errors.Is(err, skills.ErrInvalid) {
				return "", nil, fmt.Sprintf("%s: skill %q not found", deleteToolName, name), nil
			}
			return "", nil, "", err
		}
		frozen, err := json.Marshal(deleteArguments{Name: name})
		if err != nil {
			return "", nil, "", err
		}
		return fmt.Sprintf("Delete skill %q", name), frozen, "", nil
	}
}

func callSave(store skills.Store, schema json.RawMessage) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		var args saveArguments
		if wrong, err := decodeChecked(saveToolName, schema, raw, &args); err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		saved, err := store.Save(ctx, skills.Skill{
			Name:        strings.TrimSpace(args.Name),
			Description: args.Description,
			Content:     args.Content,
			References:  args.References,
		})
		if errors.Is(err, skills.ErrInvalid) {
			return toolError(saveToolName, err.Error()), nil
		}
		if err != nil {
			return tools.Result{}, err
		}
		return encodeJSON(saved)
	}
}

func callList(store skills.Store, schema json.RawMessage) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		var args listArguments
		if wrong, err := decodeChecked(listToolName, schema, raw, &args); err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		list, err := store.List(ctx)
		if err != nil {
			return tools.Result{}, err
		}
		if list == nil {
			list = []skills.Summary{}
		}
		return encodeJSON(listResponse{Skills: list})
	}
}

func callRead(store skills.Store, schema json.RawMessage) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		var args readArguments
		if wrong, err := decodeChecked(readToolName, schema, raw, &args); err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		name := strings.TrimSpace(args.Name)
		if name == "" {
			return toolError(readToolName, "name is required"), nil
		}
		sk, err := store.Get(ctx, name)
		if errors.Is(err, skills.ErrNotFound) || errors.Is(err, skills.ErrInvalid) {
			return toolError(readToolName, err.Error()), nil
		}
		if err != nil {
			return tools.Result{}, err
		}
		if strings.TrimSpace(args.File) == "" {
			return encodeJSON(readSkillResponse{
				Name:        sk.Name,
				Description: sk.Description,
				Content:     sk.Content,
				References:  sk.Summary().References,
				CreatedAt:   sk.CreatedAt,
				UpdatedAt:   sk.UpdatedAt,
			})
		}
		path, content, rErr := skills.ResolveReference(sk, args.File)
		if errors.Is(rErr, skills.ErrNotFound) || errors.Is(rErr, skills.ErrInvalid) {
			return toolError(readToolName, rErr.Error()), nil
		}
		if rErr != nil {
			return tools.Result{}, rErr
		}
		return encodeJSON(readFileResponse{Name: sk.Name, File: path, Content: content})
	}
}

func callDelete(store skills.Store, schema json.RawMessage) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		var args deleteArguments
		if wrong, err := decodeChecked(deleteToolName, schema, raw, &args); err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		name := strings.TrimSpace(args.Name)
		if name == "" {
			return toolError(deleteToolName, "name is required"), nil
		}
		deleted, err := store.Delete(ctx, name)
		if errors.Is(err, skills.ErrInvalid) {
			return toolError(deleteToolName, err.Error()), nil
		}
		if err != nil {
			return tools.Result{}, err
		}
		if !deleted {
			return toolError(deleteToolName, fmt.Sprintf("skill %q not found", name)), nil
		}
		return encodeJSON(deleteResponse{Deleted: true, Name: name})
	}
}

func decodeChecked(name string, schema, raw json.RawMessage, dst any) (wrong string, err error) {
	payload := tools.Arguments(string(raw))
	reason, err := toolschema.Check(schema, payload)
	if err != nil {
		return "", err
	}
	if reason != "" {
		return name + ": " + reason, nil
	}
	if uErr := json.Unmarshal(payload, dst); uErr != nil {
		return name + ": " + uErr.Error(), nil //nolint:nilerr // malformed tool input is returned as a tool error result.
	}
	return "", nil
}

func toolError(name, detail string) tools.Result {
	return tools.Result{Content: name + ": " + detail, IsError: true}
}

func encodeJSON(v any) (tools.Result, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return tools.Result{}, err
	}
	return tools.Result{Content: string(b)}, nil
}
