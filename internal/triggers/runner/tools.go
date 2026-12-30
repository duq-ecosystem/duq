package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
	"github.com/duq-ecosystem/duq/internal/triggers"
)

const (
	createTool = "trigger_create"
	listTool   = "trigger_list"
	updateTool = "trigger_update"
	deleteTool = "trigger_delete"
)

type createArguments struct {
	Name          string `json:"name" jsonschema:"Short human-readable name of the trigger"`
	Prompt        string `json:"prompt" jsonschema:"Instruction Duq executes when the trigger fires"`
	Kind          string `json:"kind,omitempty" jsonschema:"Optional explicit kind: at, every, cron, or event"`
	At            string `json:"at,omitempty" jsonschema:"One-shot future RFC 3339 timestamp (kind=at)"`
	Every         string `json:"every,omitempty" jsonschema:"Recurring Go duration >= 1s such as 15m or 2h (kind=every)"`
	Cron          string `json:"cron,omitempty" jsonschema:"5-field POSIX cron expression: min hour dom month dow (kind=cron)"`
	Schedule      string `json:"schedule,omitempty" jsonschema:"Schedule value when kind is passed explicitly"`
	Timezone      string `json:"timezone,omitempty" jsonschema:"Required IANA timezone for cron triggers, e.g. Europe/Moscow"`
	Channel       string `json:"channel,omitempty" jsonschema:"Optional target channel name (e.g. telegram); inferred when address is set"`
	Address       string `json:"address,omitempty" jsonschema:"Optional target chat/topic address or unique human title; defaults to active non-default topic when omitted"`
	Connector     string `json:"connector,omitempty" jsonschema:"MCP connector name or * to watch (kind=event)"`
	URI           string `json:"uri,omitempty" jsonschema:"Optional resource URI or prefix* filter for event triggers"`
	Match         string `json:"match,omitempty" jsonschema:"Optional case-insensitive substring match on signal content"`
	WindowSeconds int    `json:"window_seconds,omitempty" jsonschema:"Optional storm-coalescing window in seconds (>= 0) for event triggers"`
	Once          bool   `json:"once,omitempty" jsonschema:"Disable automatically after firing once"`
}

type listArguments struct{}

type updateArguments struct {
	ID            string  `json:"id" jsonschema:"UUID of the trigger to update"`
	Name          *string `json:"name,omitempty" jsonschema:"Updated trigger name"`
	Prompt        *string `json:"prompt,omitempty" jsonschema:"Updated trigger prompt"`
	Enabled       *bool   `json:"enabled,omitempty" jsonschema:"Enable or disable the trigger"`
	Schedule      *string `json:"schedule,omitempty" jsonschema:"Updated schedule (RFC 3339, Go duration, or 5-field cron)"`
	Timezone      *string `json:"timezone,omitempty" jsonschema:"Updated IANA timezone for cron triggers"`
	Channel       *string `json:"channel,omitempty" jsonschema:"Updated target channel name (pass empty with empty address to reset to default owner DM)"`
	Address       *string `json:"address,omitempty" jsonschema:"Updated target chat/topic address or human title (pass empty or main to reset to default owner DM)"`
	Connector     *string `json:"connector,omitempty" jsonschema:"Updated connector name or * for event triggers"`
	URI           *string `json:"uri,omitempty" jsonschema:"Updated resource URI or prefix* filter"`
	Match         *string `json:"match,omitempty" jsonschema:"Updated case-insensitive substring filter"`
	WindowSeconds *int    `json:"window_seconds,omitempty" jsonschema:"Updated storm-coalescing window in seconds (>= 0)"`
	Once          *bool   `json:"once,omitempty" jsonschema:"Whether the trigger disables itself after firing once"`
}

type deleteArguments struct {
	ID string `json:"id" jsonschema:"UUID of the trigger to delete"`
}

type listResponse struct {
	Triggers []triggers.Trigger `json:"triggers"`
}

type deleteResponse struct {
	Deleted bool   `json:"deleted"`
	ID      string `json:"id"`
}

// Tools returns the four core trigger management tools (all Consequences: false).
func (r *Runner) Tools() ([]tools.Tool, error) {
	if r == nil || r.store == nil {
		return nil, errors.New("triggers runner: store is required")
	}
	createSchema, err := toolschema.For[createArguments](toolschema.AtLeast("window_seconds", 0))
	if err != nil {
		return nil, err
	}
	listSchema, err := toolschema.For[listArguments](func(s *jsonschema.Schema) {
		s.AdditionalProperties = &jsonschema.Schema{Not: &jsonschema.Schema{}}
	})
	if err != nil {
		return nil, err
	}
	updateSchema, err := toolschema.For[updateArguments](toolschema.AtLeast("window_seconds", 0))
	if err != nil {
		return nil, err
	}
	deleteSchema, err := toolschema.For[deleteArguments]()
	if err != nil {
		return nil, err
	}
	return []tools.Tool{
		{
			Name:        createTool,
			Description: "Create a persistent time trigger (one-shot `at` RFC 3339, recurring `every` Go duration, or 5-field `cron` with IANA `timezone`) or connector `event` trigger (`connector`, optional `uri`, `match`, `window_seconds`, `once`), with optional target `channel`/`address`.",
			InputSchema: createSchema,
			Call:        r.callCreate(createSchema),
		},
		{
			Name:        listTool,
			Description: "List all persistent time and event triggers with their schedules, enabled state, and next/last run timestamps.",
			InputSchema: listSchema,
			Call:        r.callList(listSchema),
		},
		{
			Name:        updateTool,
			Description: "Update an existing trigger by `id` (enable/disable, rename, edit prompt, schedule, timezone, event filter, or target `channel`/`address`) and recompute its next run.",
			InputSchema: updateSchema,
			Call:        r.callUpdate(updateSchema),
		},
		{
			Name:        deleteTool,
			Description: "Permanently delete a trigger by `id`.",
			InputSchema: deleteSchema,
			Call:        r.callDelete(deleteSchema),
		},
	}, nil
}

func (r *Runner) callCreate(schema json.RawMessage) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		var args createArguments
		if wrong, err := decodeChecked(createTool, schema, raw, &args); err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		ch, addr := strings.TrimSpace(args.Channel), strings.TrimSpace(args.Address)
		if r.resolveTarget != nil {
			var err error
			ch, addr, err = r.resolveTarget(ctx, ch, addr)
			if err != nil {
				return toolError(createTool, err.Error()), nil
			}
		}
		args.Channel, args.Address = ch, addr
		now := r.now().UTC()
		prepared, wrong := prepareCreated(args, now)
		if wrong != "" {
			return toolError(createTool, wrong), nil
		}
		created, err := r.store.Create(ctx, prepared)
		if err != nil {
			return tools.Result{}, err
		}
		r.nudge()
		return encodeJSON(created)
	}
}

func prepareCreated(args createArguments, now time.Time) (triggers.Trigger, string) {
	kind, schedule, wrong := resolveCreateKind(args)
	if wrong != "" {
		return triggers.Trigger{}, wrong
	}
	prepared, err := triggers.ValidateAndPrepare(triggers.Trigger{
		Name:          args.Name,
		Prompt:        args.Prompt,
		Kind:          kind,
		Channel:       args.Channel,
		Address:       args.Address,
		Schedule:      schedule,
		Timezone:      args.Timezone,
		Connector:     args.Connector,
		URI:           args.URI,
		Match:         args.Match,
		WindowSeconds: args.WindowSeconds,
		Once:          args.Once,
		Enabled:       true,
		CreatedAt:     now,
	}, now)
	if err != nil {
		return triggers.Trigger{}, err.Error()
	}
	if prepared.Kind == triggers.KindAt && (prepared.NextRunAt == nil || !prepared.NextRunAt.After(now)) {
		return triggers.Trigger{}, fmt.Sprintf("at timestamp %q must be strictly in the future (now is %s)", prepared.Schedule, now.Format(time.RFC3339))
	}
	return prepared, ""
}

func inferCreateShorthand(args createArguments) (triggers.Kind, string, string) {
	at := strings.TrimSpace(args.At)
	every := strings.TrimSpace(args.Every)
	cron := strings.TrimSpace(args.Cron)
	conn := strings.TrimSpace(args.Connector)

	count := nonEmptyCount(at, every, cron, conn)
	if count > 1 {
		return "", "", "specify only one of at, every, cron, or connector"
	}
	if count == 1 && strings.TrimSpace(args.Schedule) != "" {
		return "", "", "schedule cannot be combined with at, every, cron, or connector"
	}
	switch {
	case at != "":
		return triggers.KindAt, at, ""
	case every != "":
		return triggers.KindEvery, every, ""
	case cron != "":
		return triggers.KindCron, cron, ""
	case conn != "":
		return triggers.KindEvent, "", ""
	default:
		return "", strings.TrimSpace(args.Schedule), ""
	}
}

func resolveCreateKind(args createArguments) (triggers.Kind, string, string) {
	inferred, sched, wrong := inferCreateShorthand(args)
	if wrong != "" {
		return "", "", wrong
	}
	rawKind := strings.TrimSpace(args.Kind)
	if rawKind == "" {
		if inferred == "" {
			return "", "", "specify kind or one of at, every, cron, or connector"
		}
		return inferred, sched, ""
	}
	explicit := triggers.Kind(rawKind)
	if inferred != "" && explicit != inferred {
		return "", "", fmt.Sprintf("kind %q conflicts with %q field", rawKind, inferred)
	}
	return explicit, sched, ""
}

func nonEmptyCount(values ...string) int {
	n := 0
	for _, v := range values {
		if v != "" {
			n++
		}
	}
	return n
}

func (r *Runner) callList(schema json.RawMessage) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		var args listArguments
		if wrong, err := decodeChecked(listTool, schema, raw, &args); err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		list, err := r.store.List(ctx)
		if err != nil {
			return tools.Result{}, err
		}
		if list == nil {
			list = []triggers.Trigger{}
		}
		return encodeJSON(listResponse{Triggers: list})
	}
}

func (r *Runner) callUpdate(schema json.RawMessage) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		var args updateArguments
		if wrong, err := decodeChecked(updateTool, schema, raw, &args); err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return toolError(updateTool, "id is required"), nil
		}
		now := r.now().UTC()
		var before triggers.Trigger
		var userErr error
		updated, err := r.store.Update(ctx, id, func(cur triggers.Trigger) (triggers.Trigger, error) {
			before = cur
			next, vErr := r.applyUpdateFields(ctx, cur, args, now)
			if vErr != nil {
				userErr = vErr
				return triggers.Trigger{}, vErr
			}
			return next, nil
		})
		if userErr != nil {
			return toolError(updateTool, userErr.Error()), nil //nolint:nilerr // user validation error is returned as a tool error result.
		}
		if errors.Is(err, triggers.ErrNotFound) {
			return toolError(updateTool, fmt.Sprintf("trigger %q not found", id)), nil
		}
		if err != nil {
			return tools.Result{}, err
		}
		r.syncWindow(before, updated)
		r.nudge()
		return encodeJSON(updated)
	}
}

func setOptional[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

func (r *Runner) applyUpdateFields(ctx context.Context, cur triggers.Trigger, args updateArguments, now time.Time) (triggers.Trigger, error) {
	setOptional(&cur.Name, args.Name)
	setOptional(&cur.Prompt, args.Prompt)
	setOptional(&cur.Enabled, args.Enabled)
	setOptional(&cur.Schedule, args.Schedule)
	setOptional(&cur.Timezone, args.Timezone)
	setOptional(&cur.Connector, args.Connector)
	setOptional(&cur.URI, args.URI)
	setOptional(&cur.Match, args.Match)
	setOptional(&cur.WindowSeconds, args.WindowSeconds)
	setOptional(&cur.Once, args.Once)
	if args.Channel != nil || args.Address != nil {
		ch, addr, err := r.resolveUpdateTarget(ctx, cur.Channel, cur.Address, args.Channel, args.Address)
		if err != nil {
			return triggers.Trigger{}, err
		}
		cur.Channel, cur.Address = ch, addr
	}
	prepared, err := triggers.ValidateAndPrepare(cur, now)
	if err != nil {
		return triggers.Trigger{}, err
	}
	if prepared.Kind == triggers.KindAt && prepared.Enabled && (args.Schedule != nil || args.Enabled != nil) {
		if prepared.NextRunAt == nil || !prepared.NextRunAt.After(now) {
			return triggers.Trigger{}, fmt.Errorf("at timestamp %q must be strictly in the future", prepared.Schedule)
		}
	}
	return prepared, nil
}

func (r *Runner) resolveUpdateTarget(ctx context.Context, curCh, curAddr string, reqCh, reqAddr *string) (string, string, error) {
	ch, addr := curCh, curAddr
	if reqCh != nil {
		ch = strings.TrimSpace(*reqCh)
	}
	if reqAddr != nil {
		addr = strings.TrimSpace(*reqAddr)
		if strings.EqualFold(addr, "main") {
			return "", "", nil
		}
		if addr == "" && reqCh == nil {
			ch = ""
		}
	}
	if (ch != "" || addr != "") && r.resolveTarget != nil {
		return r.resolveTarget(ctx, ch, addr)
	}
	return ch, addr, nil
}

func (r *Runner) callDelete(schema json.RawMessage) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		var args deleteArguments
		if wrong, err := decodeChecked(deleteTool, schema, raw, &args); err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return toolError(deleteTool, "id is required"), nil
		}
		deleted, err := r.store.Delete(ctx, id)
		if err != nil {
			return tools.Result{}, err
		}
		if !deleted {
			return toolError(deleteTool, fmt.Sprintf("trigger %q not found", id)), nil
		}
		r.clearWindow(id)
		r.nudge()
		return encodeJSON(deleteResponse{Deleted: true, ID: id})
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
