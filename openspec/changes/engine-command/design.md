# Design

## Context

See `proposal.md`. Today: `agent.accept` appends every message of the owner to the journal as an input, with the name
of its command; the model answers it. A press on an approval button arrives as `channel.Inbound.Approval`; the
Telegram adapter confirms an update, and answers a callback query, only after `accept` returned nil, so an update
whose `accept` did not return is delivered again after a restart. The core asks a node one thing, `Info`, over the
stream of `internal/nodes/link`; the node (`cmd/duq-node`) is a systemd service of root whose program lies in the
install directory beside `duq`, and systemd gives it `$HOME`. The core does not know the node's name; `.env` holds it
as `DUQ_NODE_NAME`.

## Goals / Non-Goals

**Goals:** the switch from the chat with one press; no state; the switch itself stays `duq switch`.

**Non-Goals:** any change of `duq switch`, of the installer or of the engines.

## Decisions

### D-1. The node's request `SwitchEngine`

`proto/duq/node/v1/link.proto` adds

```proto
// EngineSwitchCall asks the node to switch the engine of its installation.
message EngineSwitchCall { string request_id = 1; string engine = 2; }
// EngineSwitchResult is a node's result of an EngineSwitchCall; error is empty when the engine is switched.
message EngineSwitchResult { string request_id = 1; string error = 2; }
```

as `engine_switch = 3` of `ConnectResponse.frame` and `engine_switch_result = 2` of `ConnectRequest.frame`.

`nodes.Nodes` gains `SwitchEngine(ctx context.Context, name, requestID, engine string) error`: nil when the node
switched, `ErrNotConnected` for a name with no node, `*RemoteError` with the node's text otherwise.
`nodestest.Memory` records the engines asked of a name (`Switched(name) []string`) and fails them with the cause of
`Fail`; the contract suite adds that a name without a node is not connected.

`link.Link.SwitchEngine` sends the call and waits as `Info` does: for the result, the end of the stream
(`node disconnected`) or the end of `ctx`. The waiting requests of a stream become one map from the request
identifier to a channel of `*nodev1.ConnectRequest`; `receive` delivers a frame by the request identifier of
whichever result it carries.

### D-2. The node runs `duq switch`

`cmd/duq-node`: `program` gains `switchEngine func(ctx context.Context, engine string) error`. On an
`EngineSwitchCall` the link loop logs `engine switch request` with `request_id` and `engine`, calls it with the node's
context, and sends the result with the error's text. It answers one request at a time; a result that cannot be sent
ends the stream as any failed send does, and the node connects again.

`main` gives `runSwitch` (`cmd/duq-node/switch.go`): it runs `duq switch <engine>` with `os/exec`, where `duq` is the
file of that name in the directory of the node's own executable (`os.Executable`, `filepath.EvalSymlinks`), with an
environment of exactly `HOME` and `PATH` of the node's (`switchEnvironment`, a function of the lookup that the unit
test calls), and returns nil on the exit status 0, otherwise an error whose text is the program's standard
error with the surrounding white space cut, or the error of the start when that is empty. `runSwitch` starts a
program, so no unit test runs it; it is verified on production.

Rejected: the node's whole environment for the program — the node's service reads `.env` when it starts, so its
environment holds `DUQ_ENGINE` and the other variables as they were, and Docker Compose takes a variable of the
environment before the one of `.env`: the stack would be started on the engine before.
Rejected: mounting the Docker socket into the core — it gives the core root on the host.
Rejected: the node rewriting `.env` itself — `duq switch` is the one place that does.

### D-3. Messages with choices in the channel port

`internal/channel`:

```go
// Choice is one button under a message.
type Choice struct{ ID, Label string }

// ChoicePress is a press on a choice button.
type ChoicePress struct{ ID string }

// Choices sends messages with choice buttons.
type Choices interface {
	// SendChoices delivers text to the address with one button per choice.
	SendChoices(ctx context.Context, address, text string, choices []Choice) error
}
```

and `Inbound.Choice *ChoicePress`, nil for anything else.

Telegram (`internal/channel/telegram/choice.go`): `SendChoices` sends one message with the text as `Send` formats it
and one row of inline buttons, each with the callback data `ch:<ID>`. `takeCallback` hands a callback query whose
data begins with `ch:` to `accept` as an `Inbound` with `Choice`, under the rules of an approval press: a private
chat only, answered after `accept` returned nil, a refusal as too old counting as success.

### D-4. The command of the core

`internal/agent/engine.go`. `agent.New` takes, after `defaultChannel`,

```go
// Engines is the engine the core runs on, the engines there are, and the switch to another.
type Engines struct {
	Current string
	Names   []string
	Switch  func(ctx context.Context, requestID, engine string) error
}
```

`accept`, after the sender is resolved and the approval press is handled:

1. `m.Choice != nil`: from anybody but the owner, or with an `ID` that does not begin with `engine:`, it is ignored
   (nil). Otherwise the rest of the `ID` is the engine to switch to.
2. A stranger's message gets the stranger's reply, as today.
3. `m.Command == "engine"` of the owner: with exactly one word after the command in `m.Text`, that word is the engine
   to switch to; otherwise the menu. Nothing is appended to the journal.
4. Anything else is appended as today.

The menu: the text `Engine: <Current>`; in a channel that is a `channel.Choices`, sent with one choice per other
name of `Names` in their order, `ID` `engine:<name>` and `Label` `<name>`; in any other channel sent by `Send` with a
second line `Switch: /engine <name>, /engine <name>`.

The switch to `name`, all texts sent by `Send` to `m.Address`:

1. `name == Current`: `Engine: <name>`, and nil.
2. Otherwise `Switching the engine to <name>.` is sent, then `Switch(ctx, <channel>:<m.ID>, name)` is called.
3. When `ctx` has ended, the error is returned: the update stays unconfirmed, the platform delivers it again to the
   core that started on the new engine, and step 1 answers it there.
4. An error: `Engine not switched: <error text>`, and nil.
5. nil while the core still runs: `Engine not switched: the stack was not started again.`, and nil.

Rejected: an input of the journal for the command — a switch would be kept as a turn of the conversation and run
again from the journal.
Rejected: a check of the name against `Names` in the core — `duq switch` refuses an unknown engine with the names.

### D-5. Composition

`cmd/duq`: the core's configuration gains `NodeName` from `DUQ_NODE_NAME`, required. `agent.New` is given
`Engines{Current: <DUQ_ENGINE>, Names: registry.Names(), Switch: ...}` whose `Switch` calls
`SwitchEngine` of the link with `NodeName`. `deploy/compose.yaml` gives the service `duq`
`DUQ_NODE_NAME: ${DUQ_NODE_NAME:?}`.

## Risks / Trade-offs

- The stack does not start on the new engine → the core is down and says nothing; `duq switch` on the server brings
  it back. Accepted (`proposal.md`).
- The node is not connected → `Engine not switched: node not connected`.
- The press is delivered again only while Telegram keeps the update; a core down for longer than that never says
  `Engine: <name>`. Accepted: the next `/engine` shows it.

## Migration Plan

A deployment writes the new `compose.yaml` and replaces `duq`; `.env` already holds `DUQ_NODE_NAME`. The node's
program is replaced by the deployment as today.
