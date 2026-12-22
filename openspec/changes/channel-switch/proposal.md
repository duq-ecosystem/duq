## Why

The project owner: the default channel is set at Duq's first bring-up and afterwards through settings; the channels
stay inside the core behind the one interface; a new channel is easy to add to the existing ones; all channels work
through the one interface, hence one queue and one path.

Today the default channel is set once, by the installer, as `DUQ_DEFAULT_CHANNEL` of `.env`, and nothing changes it
afterwards. The application already takes a list of channels, receives from each into the one intake and the one
journal, and answers a turn in the channel of its input; but `cmd/duq` builds and gives it the default channel
alone, so a second channel could not be talked in, and a core started on another default channel would end on the
first event that names the old one (`internal/agent/command.go`, `turns.go`: `names the channel …, which the core
does not run`).

## What Changes

- **The core runs every added channel.** A registered channel is added when its credential is kept under
  `channel/<name>` and the owner has an account in it. `cmd/duq` builds each of them through its adapter, has its
  platform accept its credential, and gives all of them to the agent. The default channel is one of them and is
  built as now, with its refusals and their texts. A message of the owner in any of them goes the one path, the
  intake, the journal and a turn, and is answered in the channel it came from.
- **`/channel` shows and switches the default channel**, as `/engine` does the engine. Without a name the core
  answers `Default channel: <name>` with one button per other channel it runs that shows approvals, and the line
  `Switch: /channel <name>, …` where a channel has no buttons. With the one adapter there is today, the answer has
  no button and no line.
- **A switch is asked of the server's node**, by a new request of the port `nodes` and of `NodeService`. The node
  runs `duq switch-channel <name>` of its installation, which writes `DUQ_DEFAULT_CHANNEL` into `.env` and starts
  the stack, with no question. A name the core cannot switch to is refused before the node is asked.
- **The core that starts answers the call of the switch.** The channel command offers `command.Resumer`. The core
  that starts runs the channel the call came from as well, so the owner is answered there, at the address of the
  call, with the new default channel.
- **A card is closed in the channel it was shown in.** An approval's card is closed through the channel its
  `approval.requested` names, not through the default channel of the core that decides it: a card shown before a
  switch loses its buttons where it is.
- **Adding a channel is one adapter.** It is stated as a requirement what a new channel takes: one adapter package,
  one line of the registry, one rule of the linter, and nothing in `internal/agent` or elsewhere in `cmd/duq`.

## Capabilities

### New Capabilities

- `channel-switch`: the owner sees the default channel and switches it from the chat; the core runs every added
  channel through the one path.

### Modified Capabilities

- `node-link`: the port `Nodes` and the service `NodeService` gain the switch of the default channel; the node's
  application is given a third function of the machine.
- `foundation`: the name `switch-channel` among the names the programs share, and its wrong arguments among the
  exit statuses.

## Requirements of open changes this change builds on

- `ports-true` restates `The port Nodes` of `node-link`; this change modifies that text.
- `pipeline-trust` adds `The programs and the installer share their names` to `foundation` and restates
  `The commands of duq are one table`; this change modifies both.
- `node-ports` adds `The node's application is given two functions of the machine` to `node-link`, and
  `switch-owned-by-node` (pull request 267, open) modifies it: `node.Run` takes `node.Node`, and a switch runs in
  the node's lifetime and is logged when it returns. This change replaces that requirement by one of three
  functions, in the form of `switch-owned-by-node`, and its channel command asks the node for every name, as that
  change makes the engine command do.

**Pull request 267 merges first.** Both write `internal/node/node.go` and `cmd/duq-node/node.go`, and this change
is written on its `node.Node`. This change is archived after `ports-true`, `pipeline-trust`, `node-ports`,
`commands-apart` and `switch-owned-by-node`.

Pull request 266 (`ports-state-promises`) touches the tests of `internal/agent` and the identity in memory; no
requirement is shared with it.

## Impact

Code: new `internal/command/channelcommand`; `cmd/duq` (`channel.go`: the added channels; `core.go`: the channels
and the command given to the agent; `switch.go` and `main.go`: `duq switch-channel`); `internal/agent`
(`approval.go`: a card is closed through its channel); `internal/install` (`switch.go`: `SwitchChannel`);
`internal/programs` (`SwitchChannel`); `internal/nodes`, `internal/nodes/link`, `internal/nodes/nodestest`
(`SwitchChannel`); `proto/duq/node/v1/node.proto` and `internal/gen`; `internal/node`, `internal/node/host`,
`cmd/duq-node` (the third function); `.golangci.yaml` (the rule of `channelcommand`); `AGENTS.md`;
`docs/capabilities.md`.

Stored: nothing new. No table, no row, no secret and no variable is added.

- Which channel is the default is kept in one place, the line `DUQ_DEFAULT_CHANNEL` of `.env`, which the installer
  and `duq switch-channel` write; the core holds it only as the value it was started with.
- Which channels are added is not stored: it follows, at each start of the core, from the rows `channel/<name>` of
  the table `secrets` (`channel-choice`) and the rows of the table `channel_accounts` (`owner-identity`).
- Of each call of `/channel` the journal holds `command.received` and `command.ended`, which the application
  appends for every command, and no word of the call.

Dependencies: none added, none removed. No new process.

Deliberately absent:

- **No way to add a second channel.** `duq credential` and `duq pair` address the default channel alone, and no
  second adapter exists. This change does not say how a channel that is not the default gets its credential and
  the owner's account; until a change does, the core runs one channel and `/channel` shows no button. Not decided,
  not to be inferred.
- No rollback of `.env` after a start that failed, as `duq switch` has none: `/channel <the running default>`
  writes it back and starts the stack.
- No message to the owner in the new default channel that it became the default: the call is answered where it
  came from.
- No move of a pending approval's card to the new default channel, and no second card.
- No reading of `.env` by the core, and no request that asks the node which channel is the default.
- No degraded start: an added channel whose variable is missing or whose credential its platform refuses stops
  the core, as the default channel does.
- No check of a credential, an account or approvals by `duq switch-channel`: it knows the adapters alone, and the
  core that starts refuses the rest as it does today.
- No timeout, retry, queue or lock of a switch.
- No per-channel queue, journal or agent: one intake, one journal, one runner.
