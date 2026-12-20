package connectors

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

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

// managing is the table of the tools that manage the connectors, in their order.
var managing = []handler{ //nolint:gochecknoglobals // The table of the managing tools, read only.
	newHandler(tools.Tool{
		Name: toolSearch,
		Description: "Search the MCP servers Duq can connect: the servers shipped with Duq that are not connected " +
			"yet, then the servers of the official MCP Registry whose name has the query. An empty query lists " +
			"the shipped servers only." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string",` +
			`"description":"Words of the server's name; may be empty"}}}`),
	}, typed(func(p *Provider, ctx context.Context, args searchArguments) (string, error) {
		return p.manager.Search(ctx, args.Query)
	}), nil),
	newHandler(tools.Tool{
		Name:        toolList,
		Description: "List the connected MCP servers with their addresses and their tools with their states." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
	}, typed(func(p *Provider, ctx context.Context, _ noArguments) (string, error) {
		return p.manager.List(ctx)
	}), nil),
	newHandler(tools.Tool{
		Name: toolConnect,
		Description: "Connect an MCP server: a name connectors_search returned, or an https:// address. The owner " +
			"confirms it first." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"server":{"type":"string",` +
			`"description":"A name connectors_search returned, or an https:// address"}},"required":["server"]}`),
		Consequences: true,
	}, typed((*Provider).connect), typed((*Provider).prepareConnect)),
	newHandler(tools.Tool{
		Name: toolSetTools,
		Description: "Set how tools of a connected server run: asks (each call waits for the owner's " +
			"confirmation), free (runs at once) or off (not given to the model). The owner confirms it first." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"connector":{"type":"string","description":"The connector's name"},` +
			`"tools":{"type":"array","items":{"type":"string"},"description":"The tools' names as the server names them; empty for all"},` +
			`"state":{"type":"string","enum":["asks","free","off"]}},"required":["connector","state"]}`),
		Consequences: true,
	}, typed((*Provider).setTools), typed((*Provider).prepareSetTools)),
	newHandler(tools.Tool{
		Name: toolRefresh,
		Description: "Read the tools of a connected server again and tell what is new, changed and gone. A new or " +
			"changed tool asks the owner again." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"connector":{"type":"string","description":"The connector's name"}},"required":["connector"]}`),
	}, typed(func(p *Provider, ctx context.Context, args connectorArguments) (string, error) {
		return p.manager.Refresh(ctx, args.Connector)
	}), nil),
	newHandler(tools.Tool{
		Name:        toolRemove,
		Description: "Remove a connected server with its tools and its key. The owner confirms it first." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"connector":{"type":"string","description":"The connector's name"}},"required":["connector"]}`),
		Consequences: true,
	}, typed(func(p *Provider, ctx context.Context, args connectorArguments) (string, error) {
		return p.manager.Remove(ctx, args.Connector)
	}), nil),
}

// handler is a tool that manages the connectors: its definition, the names of the arguments it takes, read once
// from its schema, its call, and the preparation of its call before the owner's confirmation, or nil for one shown by
// the tool's description.
type handler struct {
	tool     tools.Tool
	names    []string
	calls    func(context.Context, *Provider, json.RawMessage) (string, error)
	prepares func(context.Context, *Provider, json.RawMessage) (tools.Prepared, error)
}

// newHandler returns the handler of the tool with its call and preparation. A schema that does not parse is a defect.
func newHandler(
	tool tools.Tool,
	calls func(context.Context, *Provider, json.RawMessage) (string, error),
	prepares func(context.Context, *Provider, json.RawMessage) (tools.Prepared, error),
) handler {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		panic(fmt.Sprintf("the schema of %s: %v", tool.Name, err))
	}
	return handler{tool: tool, names: slices.Sorted(maps.Keys(schema.Properties)), calls: calls, prepares: prepares}
}

// handlerOf returns the managing tool named name, and whether there is one.
func handlerOf(name string) (handler, bool) {
	i := slices.IndexFunc(managing, func(h handler) bool { return h.tool.Name == name })
	if i < 0 {
		return handler{}, false
	}
	return managing[i], true
}

// call runs a call of the tool with the arguments.
func (h handler) call(ctx context.Context, p *Provider, arguments json.RawMessage) (string, error) {
	text, err := h.calls(ctx, p, arguments)
	return text, h.refused(err)
}

// prepare prepares a call of the tool with the arguments, or shows it by the tool's description when it has no
// preparation.
func (h handler) prepare(ctx context.Context, p *Provider, arguments json.RawMessage) (tools.Prepared, error) {
	if h.prepares == nil {
		return tools.Prepared{Arguments: arguments, Card: h.tool.Description}, nil
	}
	prepared, err := h.prepares(ctx, p, arguments)
	return prepared, h.refused(err)
}

// refused returns err, or, for arguments the tool does not take, the refusal that names what the tool takes and what
// is wrong.
func (h handler) refused(err error) error {
	var wrong wrongArguments
	if errors.As(err, &wrong) {
		return tools.RefusalError{Text: wrongArgumentsText(h.tool.Name, h.names, string(wrong))}
	}
	return err
}

// wrongArguments is the error of arguments a managing tool does not take: what is wrong with them.
type wrongArguments string

func (w wrongArguments) Error() string {
	return string(w)
}

// typed returns f as a function of the arguments of a call, decoded into T.
func typed[T arguments, R any](
	f func(*Provider, context.Context, T) (R, error),
) func(context.Context, *Provider, json.RawMessage) (R, error) {
	return func(ctx context.Context, p *Provider, raw json.RawMessage) (R, error) {
		args, err := decode[T](raw)
		if err != nil {
			var none R
			return none, err
		}
		return f(p, ctx, args)
	}
}

// arguments are the typed arguments of a call of a managing tool, which say what is wrong with them.
type arguments interface {
	// validate returns what is wrong with the arguments decoded: a required one that is missing or empty; or nil.
	validate() error
}

// decode decodes the arguments of a call of a managing tool into T, once: a JSON object of the keys T takes, with the
// ones it requires. Arguments that are not are wrongArguments that say what is wrong: they are not a JSON object, the
// decoder's error, or a required argument missing or empty.
func decode[T arguments](raw json.RawMessage) (T, error) {
	var args T
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	err := d.Decode(&args)
	var typed *json.UnmarshalTypeError
	switch {
	case !json.Valid(raw) || errors.As(err, &typed) && typed.Field == "":
		err = errors.New(notObjectReason)
	case err == nil:
		err = args.validate()
	}
	if err != nil {
		return args, wrongArguments(err.Error())
	}
	return args, nil
}

// missing returns, when the value of the required argument name is empty, that it is missing or empty; or nil.
func missing(name, value string) error {
	if value == "" {
		return errors.New(missingReason(name))
	}
	return nil
}

// noArguments are the arguments of a call of a managing tool that takes none.
type noArguments struct{}

func (noArguments) validate() error { return nil }

// searchArguments are the arguments of a call of connectors_search.
type searchArguments struct {
	Query string `json:"query"`
}

func (searchArguments) validate() error { return nil }

// connectorArguments are the arguments of a call of a managing tool that names one connector.
type connectorArguments struct {
	Connector string `json:"connector"`
}

func (a connectorArguments) validate() error { return missing("connector", a.Connector) }

// connectArguments are the arguments of an approved call of connectors_connect: the server as the model gave it and
// the connector its preparation resolved.
type connectArguments struct {
	Server   string     `json:"server"`
	Resolved *Connector `json:"resolved,omitempty"`
}

func (a connectArguments) validate() error { return missing("server", a.Server) }

// setToolsArguments are the arguments of a call of connectors_set_tools.
type setToolsArguments struct {
	Connector string   `json:"connector"`
	Tools     []string `json:"tools"`
	State     string   `json:"state"`
}

func (a setToolsArguments) validate() error {
	return cmp.Or(missing("connector", a.Connector), missing("state", a.State))
}
