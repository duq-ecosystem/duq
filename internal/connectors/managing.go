package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// The tools that manage the connectors.
const (
	toolSearch   = "connectors_search"
	toolList     = "connectors_list"
	toolConnect  = "connectors_connect"
	toolSetTools = "connectors_set_tools"
	toolRefresh  = "connectors_refresh"
	toolRemove   = "connectors_remove"
)

// asksFirst tells the model how a tool of a server runs and how its key is given.
const asksFirst = " Every tool of a connected server asks the owner before each call until the owner says it may run " +
	"freely. A key is never taken from the conversation: the owner sends /key <connector> <key> to Duq."

// removeDescription is the description of connectors_remove, which is its card too.
const removeDescription = "Remove a connected server with its tools and its key. The owner confirms it first." + asksFirst

// managing is the table of the tools that manage the connectors, in their order.
var managing = []handler{ //nolint:gochecknoglobals // The table of the managing tools, read only.
	direct(tools.Tool{
		Name: toolSearch,
		Description: "Search the MCP servers Duq can connect: the servers shipped with Duq that are not connected " +
			"yet, then the servers of the official MCP Registry whose name has the query. An empty query lists " +
			"the shipped servers only." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string",` +
			`"description":"Words of the server's name; may be empty"}}}`),
	}, typed(func(p *Provider, ctx context.Context, args searchArguments) (string, error) {
		return p.manager.Search(ctx, args.Query)
	})),
	direct(tools.Tool{
		Name:        toolList,
		Description: "List the connected MCP servers with their addresses and their tools with their states." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
	}, typed(func(p *Provider, ctx context.Context, _ struct{}) (string, error) {
		return p.manager.List(ctx)
	})),
	confirmed(tools.Tool{
		Name: toolConnect,
		Description: "Connect an MCP server: a name connectors_search returned, or an https:// address. The owner " +
			"confirms it first." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"server":{"type":"string",` +
			`"description":"A name connectors_search returned, or an https:// address"}},"required":["server"]}`),
		Consequences: true,
	}, typed((*Provider).prepareConnect), prepared((*Provider).connect)),
	confirmed(tools.Tool{
		Name: toolSetTools,
		Description: "Set how tools of a connected server run: asks (each call waits for the owner's " +
			"confirmation), free (runs at once) or off (not given to the model). The owner confirms it first." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"connector":{"type":"string","description":"The connector's name"},` +
			`"tools":{"type":"array","items":{"type":"string"},"description":"The tools' names as the server names them; empty for all"},` +
			`"state":{"type":"string","enum":["asks","free","off"]}},"required":["connector","state"]}`),
		Consequences: true,
	}, typed((*Provider).prepareSetTools), prepared((*Provider).setTools)),
	direct(tools.Tool{
		Name: toolRefresh,
		Description: "Read the tools of a connected server again and tell what is new, changed and gone. A new or " +
			"changed tool asks the owner again." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"connector":{"type":"string","description":"The connector's name"}},"required":["connector"]}`),
	}, typed(func(p *Provider, ctx context.Context, args connectorArguments) (string, error) {
		return p.manager.Refresh(ctx, args.Connector)
	})),
	confirmed(tools.Tool{
		Name:        toolRemove,
		Description: removeDescription,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"connector":{"type":"string","description":"The connector's name"}},"required":["connector"]}`),
		Consequences: true,
	}, typed((*Provider).prepareRemove), prepared((*Provider).remove)),
}

// handler is a tool that manages the connectors: its definition, the rules of the arguments the model gives it, read
// once from its schema, and its run. A tool without consequences calls with the model's arguments; a tool with
// consequences prepares them for the owner's confirmation, and runs the call it prepared.
type handler struct {
	tool tools.Tool
	// takes are the names of the properties of its schema, sorted; requires are the ones it requires.
	takes, requires []string
	calls           func(context.Context, *Provider, json.RawMessage) (string, error)
	prepares        func(context.Context, *Provider, json.RawMessage) (tools.Prepared, error)
	runs            func(context.Context, *Provider, json.RawMessage) (string, error)
}

// direct returns the handler of the tool without consequences, called with the model's arguments by calls.
func direct(tool tools.Tool, calls func(context.Context, *Provider, json.RawMessage) (string, error)) handler {
	h := newHandler(tool)
	h.calls = calls
	return h
}

// confirmed returns the handler of the tool with consequences, whose call of the model's arguments is prepared by
// prepares, and whose call so prepared runs by runs once the owner confirmed it.
func confirmed(
	tool tools.Tool,
	prepares func(context.Context, *Provider, json.RawMessage) (tools.Prepared, error),
	runs func(context.Context, *Provider, json.RawMessage) (string, error),
) handler {
	h := newHandler(tool)
	h.prepares, h.runs = prepares, runs
	return h
}

// newHandler returns the handler of the tool with the rules of its schema. A schema that does not parse is a defect.
func newHandler(tool tools.Tool) handler {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		panic(fmt.Sprintf("the schema of %s: %v", tool.Name, err))
	}
	return handler{tool: tool, takes: slices.Sorted(maps.Keys(schema.Properties)), requires: schema.Required}
}

// handlerOf returns the managing tool named name, and whether there is one.
func handlerOf(name string) (handler, bool) {
	i := slices.IndexFunc(managing, func(h handler) bool { return h.tool.Name == name })
	if i < 0 {
		return handler{}, false
	}
	return managing[i], true
}

// call runs a call of the tool without consequences with the model's arguments.
func (h handler) call(ctx context.Context, p *Provider, arguments json.RawMessage) (string, error) {
	if h.calls == nil {
		return "", fmt.Errorf("%s runs only as a call the owner confirmed", h.tool.Name)
	}
	if err := h.check(arguments); err != nil {
		return "", err
	}
	text, err := h.calls(ctx, p, arguments)
	return text, h.refused(err)
}

// prepare prepares a call of the tool with consequences with the model's arguments for the owner's confirmation.
func (h handler) prepare(ctx context.Context, p *Provider, arguments json.RawMessage) (tools.Prepared, error) {
	if h.prepares == nil {
		return tools.Prepared{}, fmt.Errorf("%s runs without the owner's confirmation", h.tool.Name)
	}
	if err := h.check(arguments); err != nil {
		return tools.Prepared{}, err
	}
	out, err := h.prepares(ctx, p, arguments)
	return out, h.refused(err)
}

// run runs the call of the tool its preparation wrote, after the owner's confirmation.
func (h handler) run(ctx context.Context, p *Provider, arguments json.RawMessage) (string, error) {
	if h.runs == nil {
		return "", fmt.Errorf("%s runs without the owner's confirmation", h.tool.Name)
	}
	return h.runs(ctx, p, arguments)
}

// check returns nil for the model's arguments of a call of the tool that its schema takes: a JSON object of the
// properties it declares, each that it requires given and not empty. Otherwise it returns the refusal that names what
// the tool takes and what is wrong.
func (h handler) check(arguments json.RawMessage) error {
	var args map[string]json.RawMessage
	if json.Unmarshal(arguments, &args) != nil || args == nil {
		return h.refused(wrongArgumentsError(notObjectReason))
	}
	for _, key := range slices.Sorted(maps.Keys(args)) {
		if !slices.Contains(h.takes, key) {
			return h.refused(wrongArgumentsError(notTakenReason(key)))
		}
	}
	for _, key := range h.requires {
		if value, ok := args[key]; !ok || empty(value) {
			return h.refused(wrongArgumentsError(missingReason(key)))
		}
	}
	return nil
}

// empty reports whether the JSON value is null or the empty string.
func empty(value json.RawMessage) bool {
	var v any
	return json.Unmarshal(value, &v) == nil && (v == nil || v == "")
}

// refused returns err, or, for arguments the tool does not take, the refusal that names what the tool takes and what
// is wrong.
func (h handler) refused(err error) error {
	var wrong wrongArgumentsError
	if errors.As(err, &wrong) {
		return tools.RefusalError{Text: wrongArgumentsText(h.tool.Name, h.takes, string(wrong))}
	}
	return err
}

// wrongArgumentsError is the error of arguments a managing tool does not take: what is wrong with them.
type wrongArgumentsError string

func (w wrongArgumentsError) Error() string {
	return string(w)
}

// typed returns f as a function of the model's arguments of a call, which its schema takes, decoded into T. A value
// of another type than its property declares is a wrongArgumentsError.
func typed[T, R any](f func(*Provider, context.Context, T) (R, error)) func(context.Context, *Provider, json.RawMessage) (R, error) {
	return func(ctx context.Context, p *Provider, raw json.RawMessage) (R, error) {
		var args T
		err := json.Unmarshal(raw, &args)
		var wrongType *json.UnmarshalTypeError
		if errors.As(err, &wrongType) {
			key, _, _ := strings.Cut(wrongType.Field, ".")
			err = wrongArgumentsError(notOfTypeReason(key))
		}
		if err != nil {
			var none R
			return none, err
		}
		return f(p, ctx, args)
	}
}

// prepared returns f as a function of the arguments of a call its preparation wrote, decoded into T; arguments that
// do not decode are of no preparation of this version of Duq, and refused as not prepared.
func prepared[T any](f func(*Provider, context.Context, T) (string, error)) func(context.Context, *Provider, json.RawMessage) (string, error) {
	return func(ctx context.Context, p *Provider, raw json.RawMessage) (string, error) {
		var args T
		if json.Unmarshal(raw, &args) != nil {
			return "", tools.RefusalError{Text: notPreparedText}
		}
		return f(p, ctx, args)
	}
}

// searchArguments are the model's arguments of a call of connectors_search.
type searchArguments struct {
	Query string `json:"query"`
}

// connectorArguments are the model's arguments of a call of a managing tool that names one connector.
type connectorArguments struct {
	Connector string `json:"connector"`
}

// connectArguments are the model's arguments of a call of connectors_connect.
type connectArguments struct {
	Server string `json:"server"`
}

// connectPrepared is a call of connectors_connect its preparation wrote: the server as the model gave it and the
// connector it resolved.
type connectPrepared struct {
	Server   string     `json:"server"`
	Resolved *Connector `json:"resolved"`
}

// setToolsArguments are the model's arguments of a call of connectors_set_tools.
type setToolsArguments struct {
	Connector string   `json:"connector"`
	Tools     []string `json:"tools"`
	State     string   `json:"state"`
}

// connectorPrepared is a call of a managing tool of one connector its preparation wrote: the connector's name and its
// ID, which the call runs for only.
type connectorPrepared struct {
	Connector   string `json:"connector"`
	ConnectorID string `json:"connector_id"`
}

// setToolsPrepared is a call of connectors_set_tools its preparation wrote: the connector, the names of every tool it
// sets, and the state parsed.
type setToolsPrepared struct {
	connectorPrepared
	Tools []string `json:"tools"`
	State State    `json:"state"`
}

// serverPrepared is a call of a tool of a server its preparation wrote: the ID of the connector it runs for only, and
// the model's arguments.
type serverPrepared struct {
	ConnectorID string          `json:"connector_id"`
	Arguments   json.RawMessage `json:"arguments"`
}
