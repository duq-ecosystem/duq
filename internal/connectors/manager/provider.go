package manager

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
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

// setToolsText is the description of connectors_set_tools, and its card.
const setToolsText = "Set how tools of a connected server run: asks (each call waits for the owner's confirmation), " +
	"free (runs at once) or off (not given to the model). The owner confirms it first." + asksFirst

// managing is a tool that manages the connectors with its run.
type managing struct {
	tool tools.Tool
	run  func(ctx context.Context, arguments json.RawMessage) (tools.Result, error)
}

// Provider gives the model the tools that manage the connectors and the tools of the connected servers.
type Provider struct {
	manager *Manager
	// managing holds the tools that manage the connectors, in their order.
	managing []managing
}

var _ tools.Provider = (*Provider)(nil)

// NewProvider returns the provider of the tools of the connectors manager manages.
func NewProvider(manager *Manager) *Provider {
	p := &Provider{manager: manager}
	p.managing = []managing{
		{tools.Tool{
			Name: toolSearch,
			Description: "Search the MCP servers Duq can connect: the servers shipped with Duq that are not connected " +
				"yet, then the servers of the official MCP Registry whose name has the query. An empty query lists " +
				"the shipped servers only." + asksFirst,
			InputSchema: json.RawMessage(searchSchema),
		}, decoded(toolSearch, searchSchema, func(ctx context.Context, a searchArguments) (string, error) { return manager.Search(ctx, a.Query) })},
		{tools.Tool{
			Name:        toolList,
			Description: "List the connected MCP servers with their addresses and their tools with their states." + asksFirst,
			InputSchema: json.RawMessage(listSchema),
		}, decoded(toolList, listSchema, func(ctx context.Context, _ noArguments) (string, error) { return manager.List(ctx) })},
		{tools.Tool{
			Name: toolConnect,
			Description: "Connect an MCP server: a name connectors_search returned, or an https:// address. The owner " +
				"confirms it first." + asksFirst,
			InputSchema:  json.RawMessage(connectSchema),
			Consequences: true,
			Card:         p.connectCard,
		}, func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
			text, err := p.connect(ctx, arguments)
			return tools.Result{Content: text}, err
		}},
		{tools.Tool{
			Name:         toolSetTools,
			Description:  setToolsText,
			InputSchema:  json.RawMessage(setToolsSchema()),
			Consequences: true,
			Card:         p.setToolsCard,
		}, decoded(toolSetTools, setToolsSchema(), func(ctx context.Context, a setToolsArguments) (string, error) {
			return manager.SetTools(ctx, a.Connector, a.Tools, a.State)
		})},
		{tools.Tool{
			Name: toolRefresh,
			Description: "Read the tools of a connected server again and tell what is new, changed and gone. A new or " +
				"changed tool asks the owner again." + asksFirst,
			InputSchema: json.RawMessage(connectorSchema),
		}, decoded(toolRefresh, connectorSchema, func(ctx context.Context, a connectorArguments) (string, error) {
			return manager.Refresh(ctx, a.Connector)
		})},
		{tools.Tool{
			Name:         toolRemove,
			Description:  "Remove a connected server with its tools and its key. The owner confirms it first." + asksFirst,
			InputSchema:  json.RawMessage(connectorSchema),
			Consequences: true,
		}, decoded(toolRemove, connectorSchema, func(ctx context.Context, a connectorArguments) (string, error) {
			return manager.Remove(ctx, a.Connector)
		})},
	}
	return p
}

// connectorSchema is the input schema of a managing tool that takes a connector's name.
const connectorSchema = `{"type":"object","properties":{"connector":{"type":"string","minLength":1,` +
	`"description":"The connector's name"}},"required":["connector"],"additionalProperties":false}`

// searchSchema, listSchema and connectSchema are the input schemas of connectors_search, connectors_list and
// connectors_connect.
const (
	searchSchema = `{"type":"object","properties":{"query":{"type":"string",` +
		`"description":"Words of the server's name; may be empty"}},"additionalProperties":false}`
	listSchema    = `{"type":"object","properties":{},"additionalProperties":false}`
	connectSchema = `{"type":"object","properties":{"server":{"type":"string","minLength":1,` +
		`"description":"A name connectors_search returned, or an https:// address"}},"required":["server"],` +
		`"additionalProperties":false}`
)

// setToolsSchema returns the input schema of connectors_set_tools.
func setToolsSchema() string {
	return `{"type":"object","properties":{` +
		`"connector":{"type":"string","minLength":1,"description":"The connector's name"},` +
		`"tools":{"type":"array","items":{"type":"string"},"description":"The tools' names as the server names them; empty for all"},` +
		`"state":{"type":"string","enum":` + stateEnum() + `}},"required":["connector","state"],"additionalProperties":false}`
}

// stateEnum returns the states of a tool as a JSON array.
func stateEnum() string {
	quoted := make([]string, 0, len(connectors.States()))
	for _, s := range connectors.States() {
		quoted = append(quoted, strconv.Quote(string(s)))
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

// noArguments are the arguments of a managing tool that takes none.
type noArguments struct{}

// searchArguments are the arguments of connectors_search.
type searchArguments struct {
	Query string `json:"query"`
}

// connectArguments are the arguments of connectors_connect.
type connectArguments struct {
	Server string `json:"server"`
}

// connectorArguments are the arguments of a managing tool that takes a connector's name.
type connectorArguments struct {
	Connector string `json:"connector"`
}

// setToolsArguments are the arguments of connectors_set_tools.
type setToolsArguments struct {
	Connector string   `json:"connector"`
	Tools     []string `json:"tools"`
	State     string   `json:"state"`
}

// decode checks the arguments of the managing tool name against its schema by toolschema.Check and reads them into a
// T, and returns why they are wrong, "<tool>: <reason>", or "".
func decode[T any](name, schema string, raw json.RawMessage) (T, string, error) {
	var args T
	reason, err := toolschema.Check(json.RawMessage(schema), raw)
	if err != nil {
		return args, "", err
	}
	if reason != "" {
		return args, name + ": " + reason, nil
	}
	return args, "", json.Unmarshal(raw, &args)
}

// decoded returns the run of the managing tool name that gives action its decoded arguments, or answers why they
// are wrong with an error result.
func decoded[T any](name, schema string, action func(context.Context, T) (string, error)) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		args, wrong, err := decode[T](name, schema, raw)
		if err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		text, err := action(ctx, args)
		return tools.Result{Content: text}, err
	}
}

// List returns the tools that manage the connectors, then the tools of every connected server that are not off,
// deferred, each of the group of its connector's name.
func (p *Provider) List(ctx context.Context) ([]tools.Tool, error) {
	list := make([]tools.Tool, 0, len(p.managing))
	for _, m := range p.managing {
		list = append(list, m.tool)
	}
	kept, err := p.manager.Tools(ctx)
	for _, k := range kept {
		c, t := k.Connector, k.Tool
		list = append(list, tools.Tool{
			Name: toolName(c.Name, t.Name), Description: t.Description, InputSchema: t.InputSchema, Consequences: t.State == connectors.Asks,
			Card: serverCard(c, t), Deferred: true, Group: c.Name,
		})
	}
	return list, err
}

// cardLine is the most characters of the first line of a server's description on the card of its tool.
const cardLine = 200

// serverCard returns the card of the tool t of the server of c: the connector's title, its host and the tool, then
// the first line of the tool's description cut at cardLine characters; the arguments are frozen as they are given.
func serverCard(c connectors.Connector, t connectors.Tool) func(context.Context, json.RawMessage) (string, json.RawMessage, string, error) {
	return func(_ context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
		u, err := url.Parse(c.URL)
		if err != nil {
			return "", nil, "", err
		}
		first, _, _ := strings.Cut(t.Description, "\n")
		if line := []rune(first); len(line) > cardLine {
			first = string(line[:cardLine])
		}
		return c.Title + " (" + u.Host + "): " + t.Name + "\n" + first, arguments, "", nil
	}
}

// ServerTool is a kept tool of a connected server with its connector.
type ServerTool struct {
	Connector connectors.Connector
	Tool      connectors.Tool
}

// Tools returns every kept tool that is not off of every connector, by the connector's name and the tool's position.
func (m *Manager) Tools(ctx context.Context) ([]ServerTool, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []ServerTool
	for _, c := range list {
		kept, err := m.toolStore.Tools(ctx, c.Name)
		if err != nil {
			return nil, err
		}
		for _, t := range kept {
			if t.State != connectors.Off {
				out = append(out, ServerTool{Connector: c, Tool: t})
			}
		}
	}
	return out, nil
}

// Call runs the tool name with the arguments; a name that is no tool is the result of an unknown tool.
func (p *Provider) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	i := slices.IndexFunc(p.managing, func(m managing) bool { return m.tool.Name == name })
	if i < 0 {
		return p.manager.Call(ctx, name, arguments)
	}
	return p.managing[i].run(ctx, arguments)
}

// connect connects the connector the card of an approved connection resolved and froze in the arguments.
func (p *Provider) connect(ctx context.Context, arguments json.RawMessage) (string, error) {
	var frozen struct {
		Connector connectors.Connector `json:"connector"`
	}
	if err := json.Unmarshal(arguments, &frozen); err != nil {
		return "", err
	}
	return p.manager.connect(ctx, frozen.Connector)
}

// connectCard resolves the server of the arguments as Connect does, and returns the card of its connection and the
// arguments with the resolved connector, or why Duq does not connect it.
func (p *Provider) connectCard(ctx context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
	args, wrong, err := decode[connectArguments](toolConnect, connectSchema, arguments)
	if err != nil || wrong != "" {
		return "", nil, wrong, err
	}
	c, _, refused, err := p.manager.connector(ctx, args.Server)
	if refused != "" || err != nil {
		return "", nil, refused, err
	}
	card := "Connect " + c.Title + " — " + c.URL + " (" + c.Transport + ")"
	var asks []string
	for _, h := range asked(c.Headers) {
		asks = append(asks, h.Name)
	}
	if len(asks) > 0 {
		card += "\nAsks for: " + strings.Join(asks, ", ")
	}
	frozen, err := json.Marshal(map[string]any{"server": args.Server, "connector": c})
	return card, frozen, "", err
}

// setToolsCard returns the tool's description as the card, and the arguments with the names of every tool of the
// connector when they name none.
func (p *Provider) setToolsCard(ctx context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
	args, wrong, err := decode[setToolsArguments](toolSetTools, setToolsSchema(), arguments)
	if err != nil || wrong != "" {
		return "", nil, wrong, err
	}
	_, named, err := p.manager.named(ctx, args.Connector, args.Tools)
	if errors.Is(err, connectors.ErrNotFound) {
		return "", nil, notConnected(args.Connector), nil
	}
	if err != nil {
		return "", nil, "", err
	}
	args.Tools = named
	frozen, err := json.Marshal(args)
	return setToolsText, frozen, "", err
}

// Call calls the tool name of a connected server with the arguments; a name that is no tool is the result of an
// unknown tool, and a server that fails, or asks for a sign-in again, is an error result.
func (m *Manager) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	kept, err := m.Tools(ctx)
	if err != nil {
		return tools.Result{}, err
	}
	i := slices.IndexFunc(kept, func(k ServerTool) bool { return toolName(k.Connector.Name, k.Tool.Name) == name })
	if i < 0 {
		return tools.UnknownTool(name), nil
	}
	connector, tool := kept[i].Connector, kept[i].Tool
	server, err := m.vault.server(ctx, connector)
	if err != nil {
		return tools.Result{}, err
	}
	res, err := m.client.Call(ctx, server, tool.Name, arguments)
	if errors.Is(err, connectors.ErrUnauthorized) {
		text, err := m.unauthorized(ctx, connector, calling(connector))
		return tools.Result{Content: text, IsError: true}, err
	}
	if errors.Is(err, connectors.ErrTooLarge) {
		return tools.Result{Content: connector.Title + " " + err.Error(), IsError: true}, nil
	}
	if err != nil {
		return tools.Result{Content: connector.Title + " did not answer: " + err.Error(), IsError: true}, nil //nolint:nilerr // a server that fails is a tool error for the model, not a failure of the core.
	}
	return res, nil
}
