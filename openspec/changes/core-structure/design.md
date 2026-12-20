## Context

`internal/agent/agent.go` `accept` dispatches on `m.Command == engineCommand` and `isConnectorCommand`;
`engine.go` holds the engine menu and the switch; `connect.go` the connectors' commands. `agent.New` has eleven
positional parameters and a nil default for the gate; `approval.Gate` checks `inner == nil` in `ExecuteApproved`,
`List` and `Call`. `internal/engine/engine.go` holds `Prompt`, `formatHistoryMessage` and `writeToolPart`.
`claude.Engine.prepareTools`/`takeParts` and `antigravity.Engine.prepareTools`/`takeParts` repeat each other.
`cmd/duq/credentials.go`, `http.go`, `lookup.go` and `public.go` hold an adapter and three handlers.

## Goals / Non-Goals

**Goals:** a new command of the core is a new value handed to the agent, with no edit of `internal/agent`; no part
of the application has a default; a port package holds interfaces and value types only; one copy of the tools'
offer to a runtime; `cmd/duq` composes and nothing else.

**Non-Goals:** any change of what the owner, the model, the journal or the logs' structure observe, but the text of
an error the core logs when a command fails (D-1); the texts of the owner (owned by `client-interface`); the
package `internal/connectors` beyond the form of its commands.

## Decisions

### D-1. The command port

New port package `internal/command`, standard library only:

```go
// Command is an input of the owner that the core answers itself, past the journal.
type Command interface {
    Name() string
    Run(ctx context.Context, call Call) error
}
type Call struct {
    ID    string   // "<channel>:<message id>"
    Words []string // the words after the command; of a press on a choice, its argument alone
    Reply func(ctx context.Context, r Reply) error
}
type Reply struct {
    Text    string
    Choices []Choice // one button each, in a channel with choices
    Plain   string   // a line added after Text in a channel without choices; empty adds none
}
type Choice struct{ Argument, Label string }
```

The agent holds `map[string]command.Command`. In `accept`, a message of the owner whose `Command` is a key runs
that command; any other goes to the journal as today. A press on a choice has the identifier
`<command>:<argument>` (today's `engine:<name>`, unchanged on the wire): a press of the owner whose command is a
key runs it with `Words` of the one argument; any other press is ignored, as today. `Call.Reply` is built by the
agent: with `Choices` and a channel that implements `channel.Choices` it calls `SendChoices` with identifiers
`<name>:<argument>`; otherwise it sends `Text`, followed by a new line and `Plain` when `Plain` is not empty. An
error of `Run` is returned by `accept` as `message <channel>:<id>: /<name>: <error>`; this replaces the two wordings
of today in the log and is the only observable difference of the change.

`internal/agent/engine.go` and the fields `engines`, `connectors` leave the agent.

### D-2. The commands

- `internal/command/enginecommand`: `New(current string, names []string, switch func(ctx, requestID, engine string)
  error) command.Command`, the code of today's `internal/agent/engine.go` (menu, switch, its texts, character for
  character); `Call.ID` is the request identifier. Imports `internal/command` and the standard library.
- `internal/connectors`: `Manager.Commands() []command.Command` returns `connect`, `connectors` and `key`, each
  calling the action `Manager.Command` calls today and replying with its text. `agent.Connectors` and
  `isConnectorCommand` are removed.

### D-3. The agent is built from its parts

```go
type Parts struct {
    Log *slog.Logger; Engine engine.Engine; Gate *approval.Gate; Journal journal.Journal
    Identity identity.Identity; Limits Limits; Version Version; DefaultChannel string
    Commands []command.Command; Channels []channel.Channel
}
func New(p Parts) (*Agent, error)
```

`New` returns an error that names the part when `Log`, `Engine`, `Gate`, `Journal` or `Identity` is nil, when
`DefaultChannel` names no channel of `Channels`, or when two commands have one name. `approval.NewGate` takes a
provider that is never nil and the three `inner == nil` branches are removed; a test that offers no tools gives the
gate an empty `toolstest.Memory`.

### D-4. The history text of a CLI adapter

New package `internal/engine/transcript` holds `Prompt` with its two helpers and their tests, unchanged. It imports
`internal/engine` and `internal/dialog` and is imported only by `internal/engine/claude` and
`internal/engine/antigravity`.

### D-5. One offer of the tools

`mcpbridge.Bridge` gains

```go
// Offer makes the provider's tools the tools of the step and returns where the runtime reaches them; the zero
// Offer when provider is nil or lists none.
func (b *Bridge) Offer(ctx context.Context, provider tools.Provider) (Offer, error)
type Offer struct { URL, Token string; Tools []tools.Tool }
```

built from today's `SetStep`, `Listen` and `Token`, which become unexported if nothing else calls them. Each of the
two adapters creates its bridge in `New` and closes it in `Close`; `prepareTools` shrinks to what is the adapter's
own (the MCP config file of Claude; the names and the digest of Antigravity) and the `bridge == nil` checks go.

### D-6. What leaves `cmd/duq`

- `internal/credentials/store`: `New(store secrets.Store, engine string) engine.Credentials`, today's
  `storeCredentials`; imports `internal/engine` and `internal/secrets`; imported only by `cmd/duq`.
- `internal/api`, the inbound HTTP adapter: the request identifier middleware, `Health(log, ping, revision)`,
  `NodeLookup(log, nodes)` over an interface of the one method it calls, and `Public(log, publicURL, signIns)` with
  the client document handler. Imports `internal/nodes`, `internal/connectors`, the standard library; imported only
  by `cmd/duq`. Their tests move with them and call the handlers with `httptest.NewRecorder`.

### D-7. The rules

`docs/architecture.md`: `A-2` lists the port `command` and the inbound adapter `internal/api`; `A-3` states the
imports of `internal/command`, `internal/command/enginecommand`, `internal/engine/transcript`,
`internal/credentials/store`, `internal/api`. `.golangci.yaml` gains a depguard rule for each. `AGENTS.md` gains
their rows and loses what moved.

## Risks / Trade-offs

- The change touches `internal/approval` and `cmd/duq/core.go`, which `connector-hardening` also touches → it is
  implemented only after that change is merged.
- `client-interface` planned to move the engine's actions out of the agent itself → its design is amended to build
  on `enginecommand` before it is implemented.
- A refactoring can change behaviour unseen → every existing test stays, moved with its code; no test is deleted
  without an equal test of the same scenario; the scenarios of `engine-command`, `channel-choice` and
  `external-connectors` are verified again on the production installation.

## Migration Plan

One pull request, deployed as any version; no data changes. Rollback is the previous image.

## Open Questions

None.
