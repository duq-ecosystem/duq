package manager

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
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

// NewProvider returns the source of the tools that manage the connectors manager manages, and of the groups of the
// connected servers; or why the schemas of the managing tools cannot be built.
func NewProvider(manager *Manager) (tools.Source, error) {
	search, errSearch := toolschema.For[searchArguments]()
	list, errList := toolschema.For[noArguments]()
	connect, errConnect := toolschema.For[connectArguments](named("server"))
	setTools, errSetTools := toolschema.For[setToolsArguments](named("connector"), aState)
	connector, errConnector := toolschema.For[connectorArguments](named("connector"))
	if err := errors.Join(errSearch, errList, errConnect, errSetTools, errConnector); err != nil {
		return nil, err
	}
	managing := []tools.Tool{
		manage(tools.Tool{
			Name:        toolSearch,
			Description: searchText,
			InputSchema: search,
		}, func(ctx context.Context, a searchArguments) (string, error) {
			offers, warning, err := manager.Search(ctx, a.Query)
			if err != nil {
				return "", err
			}
			return formatSearch(offers, warning, a.Query), nil
		}),
		manage(tools.Tool{
			Name:        toolList,
			Description: "List the connected MCP servers with their addresses, connected OAuth accounts, and tools with their states." + asksFirst,
			InputSchema: list,
		}, func(ctx context.Context, _ noArguments) (string, error) {
			list, err := manager.List(ctx)
			if err != nil {
				return "", err
			}
			return formatList(list), nil
		}),
		asking(tools.Tool{
			Name: toolConnect,
			Description: "Connect an MCP server: a name connectors_search returned, or an https:// address (set add_account to " +
				"true on a connected OAuth server to sign in an additional account). The owner confirms it first. A sign-in " +
				"link is never repeated from the conversation: connecting the server again gives the link that is good now. " +
				"A connection link the owner sends reaches you as its address, marked so, with its token hidden and kept: " +
				"connect that address." + asksFirst,
			InputSchema: connect,
			Call:        manager.connectFrozen,
		}, manager.connectCard),
		asking(manage(tools.Tool{
			Name:        toolSetTools,
			Description: setToolsText,
			InputSchema: setTools,
		}, func(ctx context.Context, a setToolsArguments) (string, error) {
			c, n, err := manager.SetTools(ctx, a.Connector, a.Tools, a.State)
			return formatSetTools(c, n, a.State, err)
		}), manager.setToolsCard),
		asking(manage(tools.Tool{
			Name: toolRemove,
			Description: "Remove a connected server with what the owner decided about its tools and its key, or pass account " +
				"to disconnect one OAuth account while keeping the server connected. The owner confirms it first." + asksFirst,
			InputSchema: connector,
		}, manager.removeAction), manager.removeCard),
	}
	return source{managing: managing, manager: manager}, nil
}

func (m *Manager) removeAction(ctx context.Context, a connectorArguments) (string, error) {
	if a.Account != "" {
		c, err := m.RemoveAccount(ctx, a.Connector, a.Account)
		return formatRemoveAccount(c, a.Account, err)
	}
	c, err := m.Remove(ctx, a.Connector)
	return formatRemove(c, err)
}

// source is the tools.Source of the connectors manager: List returns the managing tools without asking any server,
// and Groups returns one tools.Group per connected server.
type source struct {
	managing []tools.Tool
	manager  *Manager
}

func (s source) List(context.Context) ([]tools.Tool, error) {
	return slices.Clone(s.managing), nil
}

func (s source) Groups(ctx context.Context) ([]tools.Group, error) {
	return s.manager.groups(ctx)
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
	Server     string `json:"server" jsonschema:"A name connectors_search returned, or an https:// address"`
	AddAccount bool   `json:"add_account,omitempty" jsonschema:"Sign in an additional account on an OAuth provider connector"`
}

// connectorArguments are the arguments of a managing tool that takes a connector's name.
type connectorArguments struct {
	Connector string `json:"connector" jsonschema:"The connector's name"`
	Account   string `json:"account,omitempty" jsonschema:"Optional OAuth account email to disconnect instead of removing the connector"`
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

// manage returns the managing tool whose call gives action the arguments decoded against the tool's schema, or
// answers why they are wrong with an error result.
func manage[T any](tool tools.Tool, action func(context.Context, T) (string, error)) tools.Tool {
	tool.Call = func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		args, wrong, err := decode[T](tool, raw)
		if err != nil || wrong != "" {
			return tools.Result{Content: wrong, IsError: wrong != ""}, err
		}
		text, err := action(ctx, args)
		return tools.Result{Content: text}, err
	}
	return tool
}

// asking returns the managing tool as one with consequences, whose card gives card the arguments decoded against the
// tool's schema, and as they are, or refuses the call with why they are wrong.
func asking[T any](
	tool tools.Tool, card func(ctx context.Context, args T, raw json.RawMessage) (string, json.RawMessage, string, error),
) tools.Tool {
	tool.Consequences = true
	tool.Card = func(ctx context.Context, raw json.RawMessage) (string, json.RawMessage, string, error) {
		args, wrong, err := decode[T](tool, raw)
		if err != nil || wrong != "" {
			return "", nil, wrong, err
		}
		return card(ctx, args, raw)
	}
	return tool
}

// cardLine is the most characters of the first line of a server's description on the card of its tool.
const cardLine = 200

// serverCard returns the card of the tool t of the server of c: the connector's title, its host or package and the tool, then
// the first line of the tool's description, of at most cardLine characters; the arguments are frozen as they are
// given.
func serverCard(c connectors.Connector, t connectors.Definition) func(context.Context, json.RawMessage) (string, json.RawMessage, string, error) {
	return func(_ context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
		host, err := host(c)
		if err != nil {
			return "", nil, "", err
		}
		first, _, _ := strings.Cut(t.Description, "\n")
		return c.Title + " (" + host + "): " + t.Name + "\n" + shortened(first), arguments, "", nil
	}
}

// host returns the host of the server of c, or the identifier of its package.
func host(c connectors.Connector) (string, error) {
	if c.Package != nil {
		return c.Package.Identifier, nil
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return "", err
	}
	return u.Host, nil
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

// unreadable reports whether schema is not a JSON Schema object Duq reads.
func unreadable(schema json.RawMessage) bool {
	_, _, err := toolschema.Read(schema)
	return err != nil
}

// groups reads the store once and returns one tools.Group per connected connector, without asking any server.
// Held holds the tools already in memory (with off tools omitted), or nil when none is held; Read calls listing,
// turning a server failure into a refusal string without beginning a sign-in.
func (m *Manager) groups(ctx context.Context) ([]tools.Group, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []tools.Group
	for _, l := range list {
		if !l.Connector.Connected {
			continue
		}
		accounts, defaultAcct, err := m.vault.accounts(ctx, l.Connector)
		if err != nil {
			return nil, err
		}
		out = append(out, m.groupFor(l.Connector, l.States, accounts, defaultAcct))
	}
	return out, nil
}

func (m *Manager) groupFor(
	c connectors.Connector,
	states map[string]connectors.State,
	accounts []string,
	defaultAcct string,
) tools.Group {
	var held []tools.Tool
	if chosen, ok := m.lists.heldChoice(c.ID); ok {
		held = m.buildTools(c, chosen.trusted, states, chosen.offered, accounts, defaultAcct)
	}
	var acctSummary atomic.Pointer[string]
	if len(accounts) > 0 {
		summary := formatAccounts(accounts, defaultAcct)
		acctSummary.Store(&summary)
	}
	return tools.Group{
		Name: c.Name,
		Note: accountGroupNote(accounts, defaultAcct),
		Held: held,
		Instructions: func() string {
			var summary string
			if cur := acctSummary.Load(); cur != nil {
				summary = *cur
			}
			return joinAccountInstructions(m.lists.instructions(c.ID), summary)
		},
		Read: func(ctx context.Context) ([]tools.Tool, string, error) {
			accts, defAcct, err := m.vault.accounts(ctx, c)
			if err != nil {
				return nil, "", err
			}
			if len(accts) > 0 {
				summary := formatAccounts(accts, defAcct)
				acctSummary.Store(&summary)
			} else {
				acctSummary.Store(nil)
			}
			listed, failed, err := m.listing(ctx, c)
			switch {
			case err != nil:
				return nil, "", err
			case failed.Refused:
				return nil, c.Title + " asks Duq to sign in again: connect it again with connectors_connect", nil
			case failed.Occurred():
				return nil, didNotAnswer(c, failed), nil
			}
			return m.buildTools(c, listed.trusted, states, listed.offered, accts, defAcct), "", nil
		},
	}
}

// buildTools builds the non-nil slice of model-facing tools for connector c from offered definitions, omitting tools
// decided off.
func (m *Manager) buildTools(
	c connectors.Connector,
	trusted bool,
	states map[string]connectors.State,
	offered []connectors.Definition,
	accounts []string,
	defaultAcct string,
) []tools.Tool {
	out := make([]tools.Tool, 0, len(offered))
	for _, t := range offered {
		runs := decided(trusted, states, t)
		if runs == connectors.Off {
			continue
		}
		out = append(out, m.buildTool(c, t, runs == connectors.Asks, accounts, defaultAcct))
	}
	return out
}

func (m *Manager) buildTool(c connectors.Connector, t connectors.Definition, asks bool, accounts []string, defaultAcct string) tools.Tool {
	if c.OAuth == nil {
		return tools.Tool{
			Name: toolName(c.Name, t.Name), Description: t.Description, InputSchema: t.InputSchema, Consequences: asks,
			Card: serverCard(c, t),
			Call: func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
				return m.call(ctx, c, t.Name, arguments)
			},
		}
	}
	if hasAccountProperty(t.InputSchema) {
		return tools.Tool{
			Name: toolName(c.Name, t.Name), Description: t.Description, InputSchema: t.InputSchema, Consequences: asks,
			Card: m.oauthNativeCard(c, t),
			Call: func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
				return m.callAccount(ctx, c, "", t.Name, arguments)
			},
		}
	}
	return tools.Tool{
		Name:         toolName(c.Name, t.Name),
		Description:  t.Description,
		InputSchema:  withAccountProperty(t.InputSchema, accounts, defaultAcct),
		Consequences: asks,
		Card:         m.oauthAccountCard(c, t),
		Call: func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
			acct, cleanArgs, wrong := extractAndStripAccount(arguments)
			if wrong != "" {
				return tools.Result{Content: wrong, IsError: true}, nil
			}
			return m.callAccount(ctx, c, acct, t.Name, cleanArgs)
		},
	}
}

func (m *Manager) oauthAccountCard(c connectors.Connector, t connectors.Definition) func(context.Context, json.RawMessage) (string, json.RawMessage, string, error) {
	return func(ctx context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
		host, err := host(c)
		if err != nil {
			return "", nil, "", err
		}
		acct, _, wrong := extractAndStripAccount(arguments)
		if wrong != "" {
			return "", nil, wrong, nil
		}
		accounts, defaultAcct, err := m.vault.accounts(ctx, c)
		if err != nil {
			return "", nil, "", err
		}
		if acct != "" && !slices.Contains(accounts, acct) {
			return "", nil, unknownAccountText(c.Title, acct, accounts), nil
		}
		if acct == "" {
			if defaultAcct == "" {
				return "", nil, c.Title + " asks Duq to sign in again: connect it again with connectors_connect", nil
			}
			acct = defaultAcct
		}
		frozen, err := stampAccountArgument(arguments, acct)
		if err != nil {
			return "", nil, "", err
		}
		first, _, _ := strings.Cut(t.Description, "\n")
		return c.Title + " [" + acct + "] (" + host + "): " + t.Name + "\n" + shortened(first), frozen, "", nil
	}
}

func (m *Manager) oauthNativeCard(c connectors.Connector, t connectors.Definition) func(context.Context, json.RawMessage) (string, json.RawMessage, string, error) {
	return func(ctx context.Context, arguments json.RawMessage) (string, json.RawMessage, string, error) {
		host, err := host(c)
		if err != nil {
			return "", nil, "", err
		}
		_, defaultAcct, err := m.vault.accounts(ctx, c)
		if err != nil {
			return "", nil, "", err
		}
		first, _, _ := strings.Cut(t.Description, "\n")
		label := c.Title
		if defaultAcct != "" {
			label += " [" + defaultAcct + "]"
		}
		return label + " (" + host + "): " + t.Name + "\n" + shortened(first), arguments, "", nil
	}
}

// frozenConnect are the arguments of connectors_connect as its card froze them: the connector it resolved.
type frozenConnect struct {
	Connector  connectors.Connector `json:"connector"`
	AddAccount bool                 `json:"add_account,omitempty"`
}

// connectFrozen connects the connector the card of an approved connection resolved and froze in the arguments.
func (m *Manager) connectFrozen(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
	var frozen frozenConnect
	if err := json.Unmarshal(arguments, &frozen); err != nil {
		return tools.Result{}, err
	}
	var outcome connectors.Outcome
	var err error
	if frozen.AddAccount {
		outcome, err = m.AddAccount(ctx, frozen.Connector.Name)
	} else {
		outcome, err = m.connect(ctx, frozen.Connector)
	}
	text, err := m.formatOutcome(ctx, outcome, err)
	return tools.Result{Content: text}, err
}

func (m *Manager) addAccountCard(ctx context.Context, server string) (string, json.RawMessage, string, error) {
	c, err := m.store.Get(ctx, server)
	if errors.Is(err, connectors.ErrNotFound) {
		return "", nil, "No MCP server is connected as " + server + ".", nil
	}
	if err != nil {
		return "", nil, "", err
	}
	if c.OAuth == nil {
		return "", nil, c.Title + " does not use a multi-account OAuth provider.", nil
	}
	card := "Add account to " + c.Title + " — " + place(c)
	if c.URL != "" {
		card += " (" + c.Transport + ")"
	}
	if !m.catalogue.checked(ctx, c) {
		card += "\n" + unchecked
	}
	frozen, err := json.Marshal(frozenConnect{Connector: c, AddAccount: true})
	return card, frozen, "", err
}

// connectCard resolves the server of the arguments as Connect does, and returns the card of its connection, which
// ends with the mark of a server that is not checked, and the arguments with the resolved connector, or why Duq does
// not connect it.
func (m *Manager) connectCard(ctx context.Context, args connectArguments, _ json.RawMessage) (string, json.RawMessage, string, error) {
	if args.AddAccount {
		return m.addAccountCard(ctx, args.Server)
	}
	r, err := m.connector(ctx, args.Server)
	if r.refused != "" || err != nil {
		return "", nil, r.refused, err
	}
	c := r.connector
	card := "Connect " + c.Title + " — " + place(c)
	if c.URL != "" {
		card += " (" + c.Transport + ")"
	}
	keys, err := m.vault.keys(ctx, c)
	if err != nil {
		return "", nil, "", err
	}
	var asks []string
	for _, h := range asked(c.Headers) {
		if _, given := keys[h.Name]; !given {
			asks = append(asks, h.Name)
		}
	}
	if len(asks) > 0 {
		card += "\nAsks for: " + strings.Join(asks, ", ")
	}
	if !m.catalogue.checked(ctx, c) {
		card += "\n" + unchecked
	}
	frozen, err := json.Marshal(frozenConnect{Connector: c})
	return card, frozen, "", err
}

// setToolsCard returns the line of what the call sets as the card, and the arguments with the names of every tool the
// server of the connector lists when they name none; or refuses the call of a server that failed its listing.
func (m *Manager) setToolsCard(ctx context.Context, args setToolsArguments, _ json.RawMessage) (string, json.RawMessage, string, error) {
	var card string
	_, err := m.on(ctx, args.Connector, func(c connectors.Connector) (connectors.Connector, error) {
		_, chose, told, err := m.chosen(ctx, c, args.Tools)
		if err != nil {
			return c, err
		}
		if told != "" {
			return c, connectors.ActionRefusalError{Text: told}
		}
		args.Tools = chose
		card = "Set " + toolCount(len(chose)) + " of " + c.Title + " to " + args.State
		return c, nil
	})
	if err != nil {
		var refusal connectors.ActionRefusalError
		if errors.As(err, &refusal) {
			return "", nil, refusal.Text, nil
		}
		return "", nil, "", err
	}
	frozen, err := json.Marshal(args)
	return card, frozen, "", err
}

// removeCard returns the line of the server the call removes as the card, with the arguments as they are, or refuses
// the call of a server that is not connected.
func (m *Manager) removeCard(ctx context.Context, args connectorArguments, arguments json.RawMessage) (string, json.RawMessage, string, error) {
	var card string
	_, err := m.on(ctx, args.Connector, func(c connectors.Connector) (connectors.Connector, error) {
		if args.Account == "" {
			card = "Remove " + c.Title + " — " + place(c)
			return c, nil
		}
		if c.OAuth == nil {
			return c, connectors.ActionRefusalError{Text: c.Title + " does not use a multi-account OAuth provider."}
		}
		names, _, err := m.vault.accounts(ctx, c)
		if err != nil {
			return c, err
		}
		if !slices.Contains(names, args.Account) {
			return c, connectors.ActionRefusalError{Text: unknownAccountText(c.Title, args.Account, names)}
		}
		card = "Disconnect account " + args.Account + " from " + c.Title
		return c, nil
	})
	if err != nil {
		var refusal connectors.ActionRefusalError
		if errors.As(err, &refusal) {
			return "", nil, refusal.Text, nil
		}
		return "", nil, "", err
	}
	return card, arguments, "", nil
}

// call calls the tool of the server of the connector with the arguments; a server that fails, or asks for a sign-in
// again, is an error result, and so are connectors.ErrSignedOut, which the port returns in the chain of its error, and
// a sign-in that found the connector gone; any other error is the core's.
func (m *Manager) call(ctx context.Context, connector connectors.Connector, tool string, arguments json.RawMessage) (tools.Result, error) {
	return m.callAccount(ctx, connector, "", tool, arguments)
}

func (m *Manager) callAccount(ctx context.Context, connector connectors.Connector, account, tool string, arguments json.RawMessage) (tools.Result, error) {
	var res tools.Result
	held, failed, err := m.sessionForAccount(ctx, connector, account)
	if !failed.Occurred() && err == nil {
		res, failed, err = held.session.Call(ctx, tool, arguments)
	}
	switch {
	case errors.Is(err, connectors.ErrSignedOut):
		return tools.Result{Content: connector.Title + " did not answer: " + connectors.ErrSignedOut.Error(), IsError: true}, nil
	case err != nil:
		var refusal connectors.ActionRefusalError
		if errors.As(err, &refusal) {
			return tools.Result{Content: refusal.Text, IsError: true}, nil
		}
		return tools.Result{}, err
	case failed.Refused:
		outcome, err := m.begin(ctx, connector)
		outcome, err = unlessGoneOutcome(connector.Name, outcome, err)
		text, err := m.formatOutcome(ctx, outcome, err)
		return tools.Result{Content: text, IsError: true}, err
	case failed.Occurred():
		return tools.Result{Content: connector.Title + " did not answer: " + failed.Cause.Error(), IsError: true}, nil
	}
	return res, nil
}
