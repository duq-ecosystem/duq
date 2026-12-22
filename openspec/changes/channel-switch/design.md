## Context

**The application.** `agent.Parts.Channels` is a list, and `agent.New` refuses two of one name (`byName`).
`Agent.Run` runs `Receive` of every channel into the one `intake.accept`, which appends to the one ledger; the one
runner advances the turns and the commands in the journal's order. A turn's answer is sent through the channel its
input names (`turns.deliverAnswer`), and a command's reply through the channel its call names (`commands.run`).
The place of approvals, of the greeting and of notices is the owner's account in `Parts.DefaultChannel`
(`Agent.Start`). An event that names a channel the core does not run is the runner's error and ends the core.

**The composition root.** `cmd/duq/channel.go` reads `DUQ_DEFAULT_CHANNEL`, asks the registry for that one adapter
(`open.channels`, `registry.Get`), and builds that one channel from its kept credential; `core.go` gives the agent
`Channels: []channel.Channel{ch}`.

**The engine switch.** `enginecommand` shows the engine and asks a function for the switch; `cmd/duq` gives it
`nodes.SwitchEngine` of the node `DUQ_NODE_NAME`. The node runs `duq switch <engine>` beside its own program
(`host.Installation.Switch`), which writes `.env` through `internal/atomicfile` and runs
`docker compose up -d --wait`. The core that starts finds the command without an end and calls `Resume`
(`commands.answer`). `switch-owned-by-node` (pull request 267) makes the command ask the node for every name, runs
the switch in the node's lifetime and logs its outcome.

**Approvals.** `approvals.decide` closes a card through `cards`, the default channel of the running core, with the
address and the message identifier of the card; `approval.requested` names the channel the card is shown in.

## Structure

No table, variable, process or library is added.

| Name | What changes | Decision |
|---|---|---|
| `internal/command/channelcommand` | New package: `New`, the command `/channel`, a `command.Command` and a `command.Resumer` | D-3, D-4, D-5 |
| `cmd/duq/channel.go` | Builds every added channel; tells which of them show approvals | D-1, D-2 |
| `cmd/duq/outside.go` | `open.channels` gives the adapters by name, `registry.Adapters`, in place of one adapter by its name | D-1 |
| `cmd/duq/core.go` | Gives the agent all the channels and the channel command | D-1, D-3 |
| `cmd/duq/switch.go`, `main.go` | The row `switch-channel` of the table of commands | D-6 |
| `internal/agent/approval.go` | `decide` closes a card through the channel of its approval | D-8 |
| `internal/install/switch.go` | `SwitchChannel`, beside `Switch`, on the same reader and writer of `.env` and the same start | D-6 |
| `internal/programs` | The name `SwitchChannel`, `switch-channel` | D-6 |
| `internal/nodes`, `nodestest` | `Nodes.SwitchChannel`; the nodes in memory and the contract take it | D-7 |
| `internal/nodes/link` | `SwitchChannel` calls the node's RPC | D-7 |
| `proto/duq/node/v1/node.proto` | The RPC `SwitchChannel` with `SwitchChannelRequest` (`request_id`, `channel`) and an empty `SwitchChannelResponse` | D-7 |
| `internal/node` | `Node.SwitchChannel`, the third function; the service's handler | D-7 |
| `internal/node/host` | `Installation.SwitchChannel` runs `duq switch-channel <channel>`; the start of `duq` beside the node is written once for both switches | D-7 |
| `.golangci.yaml` | The strict rule of `channelcommand` and `only-command-channelcommand` | D-3 |

Dependencies: `channelcommand` imports the standard library and `internal/command`. `cmd/duq` imports it.
`internal/install` is given the channel adapters as values and imports no registry, as it is given the engines.
`internal/agent` imports nothing new.

## Decisions

- **D-1 The added channels are found at the start.** After the store is open, `cmd/duq` builds the default channel
  as today, with today's refusals and texts. Then, for every other name of the registry in the order of the names,
  it reads the credential (`provision.Credential`) and the owner's accounts (`identity.Owner`, read once): a name
  with both is built by `adapter.New` and checked by `Check`, and an error of either ends the start with the name
  in front, `the channel <name>: <error>`. A name without a credential or without an account is skipped without a
  line. All the built channels go to `agent.Parts.Channels`. An installation without an owner builds the default
  channel alone, and the agent's start refuses it as today.

  *Rejected:* a variable that lists the channels to run: a second place of a fact the store already holds.
  *Rejected:* skipping an added channel that does not start: a degraded mode.

- **D-2 What `/channel` offers.** `cmd/duq` gives the command the names of the built channels, other than the
  default, that implement `channel.Approvals`, sorted: the default channel must show approvals (`agent.New`), so a
  core switched to any other would not start. The list is made once, at the start; a channel added later is
  offered by the core that starts next.

- **D-3 The command mirrors `/engine`.** `channelcommand.New` takes the default channel, the names of D-2 and a
  function that asks for the switch with the call's identifier and a name. `Run` without exactly one word replies
  the menu: `Default channel: <name>`, one `command.Choice` per offered name with the name as its argument and its
  label, and the plain line `Switch: /channel <name>, …`, empty when nothing is offered. The buttons, the press
  `channel:<name>` and the plain line in a channel without choices are the application's (`agent.reply`), which is
  not changed.

- **D-4 A switch.** With one word: a name that is neither the default nor offered is replied
  `Default channel not switched: <name> is not a channel Duq runs with approvals.` and the function is not called.
  Otherwise the command replies `Switching the default channel to <name>.` and calls the function, for the default
  channel too, as `switch-owned-by-node` D-1 does for the engine: it returns an installation whose `.env` a failed
  start left on another channel. When the function returns and the context has not ended: an error is replied
  `Default channel not switched: <text>`; success for the default channel is replied the menu; success for another
  name is replied `Default channel not switched: the stack was not started again.` A context that ended means the
  core is stopping: nothing more is sent and `Run` returns nil.

- **D-5 The call of a switch is resumed where it was called.** `Resume` replies the menu and asks nothing. This
  needs no new mechanism: the call's `command.received` names its channel and address; the core that starts runs
  that channel, which is still added (D-1: the switch changes neither its credential nor the owner's account);
  `commands.run` finds it and `commands.answer`, holding no words of the call, calls `Resume` with a reply bound to
  that channel and address, then appends `command.ended`. A turn open at the switch is answered in its channel the
  same way.

- **D-6 `duq switch-channel`.** `install.SwitchChannel` takes the install directory, the streams, the stack, the
  engine adapters and the channel adapters. It refuses a name of no adapter with the registry's text,
  `no channel adapter named "<name>"`, reads `.env` (`installed`), and, unless `.env` names the channel already,
  writes it whole with `DUQ_DEFAULT_CHANNEL` set, by the configuration and `replace` that `Switch` uses; then it
  starts the stack with the adapter of the engine `.env` names (`start`) and prints `Default channel: <name>`. It
  does not read `HOME`. `cmd/duq` runs it for the one argument and ends with the status 2 and
  `usage: duq switch-channel <channel>` otherwise.

  *Rejected:* a flag of `duq switch`: its one argument is an engine, and the node would build a flag.

- **D-7 The request to the node.** `Nodes.SwitchChannel` is `SwitchEngine` with a channel's name: the link calls
  the RPC, and its errors are the port's. The node's handler logs `channel switch request`, runs
  `Node.SwitchChannel` in the context of `Run` (`switch-owned-by-node` D-3), logs `channel switched` or
  `channel not switched`, and answers with the outcome. `buf breaking` holds: an RPC and two messages are added.

  *Rejected:* one RPC for both switches with a kind: a field that chooses a program's command is a second place of
  the names `internal/programs` holds.

- **D-8 A card is closed where it was shown.** `approvals` is given the channels by name; `decide` takes the
  channel its approval names and calls `ResolveApproval` of it. A channel of that name that the core does not run,
  or that shows no approvals, is logged as `approval card not closed`, as a failed removal is today; the decision
  is appended all the same. New cards go to the default channel through `cards`, unchanged.

## Risks

- A second added channel whose platform refuses its credential stops Duq in every channel, until the credential is
  replaced or removed.
- After a switch, the buttons of a pending card stay in the former default channel and still decide; the next card
  appears in the new one.
- A switch whose start failed after the core was stopped is told by the node's log alone, as an engine switch is.
- No production scenario switches between two channels: one adapter exists. Every path that needs two channels is
  held by a pipeline scenario on the channels in memory.
