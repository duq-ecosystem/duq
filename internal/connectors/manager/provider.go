package manager

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
	"github.com/google/jsonschema-go/jsonschema"
)

// The tools that manage the connectors.
const (
	toolSearch   = managingPrefix + "_search"
	toolList     = managingPrefix + "_list"
	toolConnect  = managingPrefix + "_connect"
	toolSetTools = managingPrefix + "_set_tools"
	toolRefresh  = managingPrefix + "_refresh"
	toolRemove   = managingPrefix + "_remove"
)

// asksFirst tells the model how a tool of a server runs and how its key is given.
const asksFirst = " Every tool of a connected server asks the owner before each call until the owner says it may run " +
	"freely. A key is never taken from the conversation: the owner sends /key <connector> <key> to Duq."

// searchText is the description of connectors_search.
const searchText = "Search the MCP servers Duq can connect: the servers shipped with Duq that are not connected " +
	"yet, then the servers of the official MCP Registry whose name has the query. An empty query lists " +
	"the shipped servers only." + asksFirst

// setToolsText is the description of connectors_set_tools.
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

// NewProvider returns the provider of the tools of the connectors manager manages, or why their schemas cannot be built.
func NewProvider(manager *Manager) (*Provider, error) {
	search, errSearch := toolschema.For[searchArguments]()
	list, errList := toolschema.For[noArguments]()
	connect, errConnect := toolschema.For[connectArguments](named("server"))
	setTools, errSetTools := toolschema.For[setToolsArguments](named("connector"), aState)
	connector, errConnector := toolschema.For[connectorArguments](named("connector"))
	if err := errors.Join(errSearch, errList, errConnect, errSetTools, errConnector); err != nil {
		return nil, err
	}
	p := &Provider{manager: manager}
	p.managing = []managing{
		manage(tools.Tool{
			Name:        toolSearch,
			Description: searchText,
			InputSchema: search,
		}, func(ctx context.Context, a searchArguments) (string, error) { return manager.Search(ctx, a.Query) }),
		manage(tools.Tool{
			Name:        toolList,
			Description: "List the connected MCP servers with their addresses and their tools with their states." + asksFirst,
			InputSchema: list,
		}, func(ctx context.Context, _ noArguments) (string, error) { return manager.List(ctx) }),
		{tools.Tool{
			Name: toolConnect,
			Description: "Connect an MCP server: a name connectors_search returned, or an https:// address. The owner " +
				"confirms it first. A sign-in link is never repeated from the conversation: connecting the server " +
				"again gives the link that is good now." + asksFirst,
			InputSchema:  connect,
			Consequences: true,
			Card:         p.connectCard,
		}, func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
			text, err := p.connect(ctx, arguments)
			return tools.Result{Content: text}, err
		}},
		manage(tools.Tool{
			Name:         toolSetTools,
			Description:  setToolsText,
			InputSchema:  setTools,
			Consequences: true,
			Card:         p.setToolsCard,
		}, func(ctx context.Context, a setToolsArguments) (string, error) {
			return manager.SetTools(ctx, a.Connector, a.Tools, a.State)
		}),
		manage(tools.Tool{
			Name: toolRefresh,
			Description: "Read the tools of a connected server again and tell what is new, changed and gone. A new or " +
				"changed tool asks the owner again." + asksFirst,
			InputSchema: connector,
		}, func(ctx context.Context, a connectorArguments) (string, error) {
			return manager.Refresh(ctx, a.Connector)
		}),
		manage(tools.Tool{
			Name:         toolRemove,
			Description:  "Remove a connected server with its tools and its key. The owner confirms it first." + asksFirst,
			InputSchema:  connector,
			Consequences: true,
			Card:         p.removeCard,
		}, func(ctx context.Context, a connectorArguments) (string, error) {
			return manager.Remove(ctx, a.Connector)
		}),
	}
	return p, nil
}

// named returns the edit of a schema whose property is a name, which is not empty.
func named(property string) func(*jsonschema.Schema) {
	return func(s *jsonschema.Schema) { s.Properties[property].MinLength = jsonschema.Ptr(1) }
}

// aState makes the state of the schema of connectors_set_tools one of the states of a tool.
func aState(s *jsonschema.Schema) {
	for _, state := range connectors.States() {
		s.Properties["state"].Enum = append(s.Properties["state"].Enum, state)
	}
}

// noArguments are the arguments of a managing tool that takes none.
type noArguments struct{}

// searchArguments are the arguments of connectors_search.
type searchArguments struct {
	Query string `json:"query,omitempty" jsonschema:"Words of the server's name; may be empty"`
}

// connectArguments are the arguments of connectors_connect.
type connectArguments struct {
	Server string `json:"server" jsonschema:"A name connectors_search returned, or an https:// address"`
}

// connectorArguments are the arguments of a managing tool that takes a connector's name.
type connectorArguments struct {
	Connector string `json:"connector" jsonschema:"The connector's name"`
}

// setToolsArguments are the arguments of connectors_set_tools.
type setToolsArguments struct {
	Connector string   `json:"connector" jsonschema:"The connector's name"`
	Tools     []string `json:"tools,omitempty" jsonschema:"The tools' names as the server names them; empty for all"`
	State     string   `json:"state"`
}

// decode checks the arguments of the managing tool against its schema by toolschema.Check and reads them into a T,
// and returns why they are wrong, "<tool>: <reason>", or "".
func decode[T any](tool tools.Tool, raw json.RawMessage) (T, string, error) {
	var args T
	reason, err := toolschema.Check(tool.InputSchema, raw)
	if err != nil {
		return args, "", err
	}
	if reason != "" {
		return args, tool.Name + ": " + reason, nil
	}
	return args, "", json.Unmarshal(raw, &args)
}

// manage returns the managing tool with the run that gives action the arguments decoded against the tool's schema,
// or answers why they are wrong with an error result.
func manage[T any](tool tools.Tool, action func(context.Context, T) (string, error)) managing {
	return managing{tool: tool, run: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		args, wrong, err := decode[T](tool, raw)
		if err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		text, err := action(ctx, args)
		return tools.Result{Content: text}, err
	}}
}

// List returns the tools that manage the connectors, then the tools of every connected server that are not off,
// deferred, each of the group of its connector's name.
func (p *Provider) List(ctx context.Context) ([]tools.Tool, error) {
	list := make([]tools.Tool, 0, len(p.managing))
	for _, m := range p.managing {
		list = append(list, m.tool)
	}
	kept, err := p.manager.kept(ctx)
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
// the first line of the tool's description, of at most cardLine characters; the arguments are frozen as they are
// given.
func serverCard(c connectors.Connector, t connectors.Tool) func(context.Context, json.RawMessage) (string, json.RawMessage, string, error) {
	return func(_ context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
		u, err := url.Parse(c.URL)
		if err != nil {
			return "", nil, "", err
		}
		first, _, _ := strings.Cut(t.Description, "\n")
		return c.Title + " (" + u.Host + "): " + t.Name + "\n" + shortened(first), arguments, "", nil
	}
}

// shortened returns line whole when it has at most cardLine characters, and otherwise its words within cardLine
// characters, or its first cardLine characters when the first word is longer, followed by an ellipsis.
func shortened(line string) string {
	runes := []rune(line)
	if len(runes) <= cardLine {
		return line
	}
	within := string(runes[:cardLine+1])
	if space := strings.LastIndexFunc(within, unicode.IsSpace); space > 0 {
		return strings.TrimRightFunc(within[:space], unicode.IsSpace) + "…"
	}
	return string(runes[:cardLine]) + "…"
}

// serverTool is a kept tool of a connected server with its connector.
type serverTool struct {
	Connector connectors.Connector
	Tool      connectors.Tool
}

// unreadable reports whether schema is no JSON Schema Duq resolves: a tool with such a schema is neither kept nor
// given to the model.
func unreadable(schema json.RawMessage) bool {
	_, err := toolschema.Check(schema, nil)
	return err != nil
}

// kept returns every kept tool that is not off and whose schema Duq reads, of every connector, by the connector's name
// and the tool's position. A connector removed while they are read has none.
func (m *Manager) kept(ctx context.Context) ([]serverTool, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []serverTool
	for _, c := range list {
		kept, _, err := m.tools(ctx, c.Name)
		if err != nil {
			return nil, err
		}
		for _, t := range kept {
			if t.State != connectors.Off && !unreadable(t.InputSchema) {
				out = append(out, serverTool{Connector: c, Tool: t})
			}
		}
	}
	return out, nil
}

// Call runs the tool name with the arguments; a name that is no tool is the result of an unknown tool.
func (p *Provider) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	i := p.index(name)
	if i < 0 {
		return p.manager.call(ctx, name, arguments)
	}
	return p.managing[i].run(ctx, arguments)
}

// index returns the place of the managing tool name, or -1.
func (p *Provider) index(name string) int {
	return slices.IndexFunc(p.managing, func(m managing) bool { return m.tool.Name == name })
}

// managed returns the managing tool name, whose card reads its arguments by its schema.
func (p *Provider) managed(name string) tools.Tool {
	return p.managing[p.index(name)].tool
}

// frozenConnect are the arguments of connectors_connect as its card froze them: the connector it resolved.
type frozenConnect struct {
	Connector connectors.Connector `json:"connector"`
}

// connect connects the connector the card of an approved connection resolved and froze in the arguments.
func (p *Provider) connect(ctx context.Context, arguments json.RawMessage) (string, error) {
	var frozen frozenConnect
	if err := json.Unmarshal(arguments, &frozen); err != nil {
		return "", err
	}
	return p.manager.connect(ctx, frozen.Connector)
}

// connectCard resolves the server of the arguments as Connect does, and returns the card of its connection and the
// arguments with the resolved connector, or why Duq does not connect it.
func (p *Provider) connectCard(ctx context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
	args, wrong, err := decode[connectArguments](p.managed(toolConnect), arguments)
	if err != nil || wrong != "" {
		return "", nil, wrong, err
	}
	r, err := p.manager.connector(ctx, args.Server)
	if r.refused != "" || err != nil {
		return "", nil, r.refused, err
	}
	c := r.connector
	card := "Connect " + c.Title + " — " + c.URL + " (" + c.Transport + ")"
	var asks []string
	for _, h := range asked(c.Headers) {
		asks = append(asks, h.Name)
	}
	if len(asks) > 0 {
		card += "\nAsks for: " + strings.Join(asks, ", ")
	}
	frozen, err := json.Marshal(frozenConnect{Connector: c})
	return card, frozen, "", err
}

// setToolsCard returns the line of what the call sets as the card, and the arguments with the names of every tool of
// the connector when they name none.
func (p *Provider) setToolsCard(ctx context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
	args, wrong, err := decode[setToolsArguments](p.managed(toolSetTools), arguments)
	if err != nil || wrong != "" {
		return "", nil, wrong, err
	}
	c, told, err := p.manager.known(ctx, args.Connector, notConnected(args.Connector))
	if told != "" || err != nil {
		return "", nil, told, err
	}
	_, named, err := p.manager.named(ctx, args.Connector, args.Tools)
	if err != nil {
		removed, err := unlessRemoved(args.Connector, "", err)
		return "", nil, removed, err
	}
	args.Tools = named
	frozen, err := json.Marshal(args)
	return "Set " + toolCount(len(named)) + " of " + c.Title + " to " + args.State, frozen, "", err
}

// removeCard returns the line of the server the call removes as the card, with the arguments as they are.
func (p *Provider) removeCard(ctx context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
	args, wrong, err := decode[connectorArguments](p.managed(toolRemove), arguments)
	if err != nil || wrong != "" {
		return "", nil, wrong, err
	}
	c, told, err := p.manager.known(ctx, args.Connector, notConnected(args.Connector))
	if told != "" || err != nil {
		return "", nil, told, err
	}
	return "Remove " + c.Title + " — " + c.URL, arguments, "", nil
}

// call calls the tool name of a connected server with the arguments; a name that is no tool is the result of an
// unknown tool, a server that fails, or asks for a sign-in again, is an error result, and so is the manager's own
// errSignedOut, which the port returns in the chain of its error; any other error is the core's.
func (m *Manager) call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	kept, err := m.kept(ctx)
	if err != nil {
		return tools.Result{}, err
	}
	i := slices.IndexFunc(kept, func(k serverTool) bool { return toolName(k.Connector.Name, k.Tool.Name) == name })
	if i < 0 {
		return tools.UnknownTool(name), nil
	}
	connector, tool := kept[i].Connector, kept[i].Tool
	server, err := m.vault.server(ctx, connector)
	if err != nil {
		return tools.Result{}, err
	}
	res, failed, err := m.client.Call(ctx, server, tool.Name, arguments)
	switch {
	case errors.Is(err, errSignedOut):
		return tools.Result{Content: connector.Title + " did not answer: " + errSignedOut.Error(), IsError: true}, nil
	case err != nil:
		return tools.Result{}, err
	case failed.Kind == connectors.Refused:
		text, err := m.begin(ctx, connector, true)
		return tools.Result{Content: text, IsError: true}, err
	case errors.Is(failed.Cause, connectors.ErrTooLarge):
		return tools.Result{Content: connector.Title + " " + failed.Cause.Error(), IsError: true}, nil
	case failed.Kind != 0:
		return tools.Result{Content: connector.Title + " did not answer: " + failed.Cause.Error(), IsError: true}, nil
	}
	return res, nil
}
