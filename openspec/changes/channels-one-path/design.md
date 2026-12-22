## Context

**The application.** `agent.Parts.Channels` is a list, and `agent.New` refuses two of one name (`byName`).
`Agent.Run` runs `Receive` of every channel into the one `intake.accept`, which appends to the one ledger; the one
runner advances the turns and the commands in the journal's order. A turn's answer is sent through the channel its
input names (`turns.deliverAnswer`). The place of approvals, of the greeting and of notices is the owner's account
in `Parts.DefaultChannel` (`Agent.Start`). An event that names a channel the core does not run is the runner's error
and ends the core.

**The composition root.** `cmd/duq/channel.go` reads `DUQ_DEFAULT_CHANNEL`, asks the registry for that one adapter
(`open.channels`, `registry.Get`), and builds that one channel from its kept credential; `core.go` gives the agent
`Channels: []channel.Channel{ch}`.

**Approvals.** `approvals.decide` closes a card through `cards`, the default channel of the running core, with the
address and the message identifier of the card; `approval.requested` names the channel the card is shown in.

## Structure

No package, table, variable, process or library is added.

| Name | What changes | Decision |
|---|---|---|
| `cmd/duq/channel.go` | Builds every added channel | D-1 |
| `cmd/duq/outside.go` | `open.channels` gives the adapters by name, `registry.Adapters`, in place of one adapter by its name | D-1 |
| `cmd/duq/core.go` | Gives the agent all the channels | D-1 |
| `internal/agent/approval.go` | `decide` closes a card through the channel of its approval | D-2 |

Dependencies: none change. `internal/agent` imports nothing new.

## Decisions

- **D-1 The added channels are found at the start.** After the store is open, `cmd/duq` builds the default channel
  as today, with today's refusals and texts; a default channel of no adapter is refused with the variable and the
  registry's text, as today. Then, for every other name of the registry in the order of the names, it reads the
  owner's accounts (`identity.Owner`, read once) and the credential (`provision.Credential`): a name with both is
  built by `adapter.New` and checked by `Check`, and an error of either ends the start with the name in front,
  `the channel <name>: <error>`. A name without a credential or without an account is skipped without a line. All
  the built channels go to `agent.Parts.Channels`. An installation without an owner builds the default channel
  alone, and the agent's start refuses it as today.

  *Rejected:* a variable that lists the channels to run: a second place of a fact the store already holds.
  *Rejected:* skipping an added channel that does not start: a degraded mode.

- **D-2 A card is closed where it was shown.** `approvals` is given the channels by name; `decide` takes the
  channel its approval names and calls `ResolveApproval` of it. A channel of that name that the core does not run,
  or that shows no approvals, is logged as `approval card not closed`, as a failed removal is today; the decision
  is appended all the same. New cards go to the default channel through `cards`, unchanged. This holds without any
  command that switches: the default channel is the value the core is started with, and an installation started
  with another one decides the cards the journal holds from before.

## Risks

- A second added channel whose platform refuses its credential stops Duq in every channel, until the credential is
  replaced or removed.
- No production scenario runs two channels: one adapter exists. Every path that needs two channels is held by a
  pipeline scenario on the channels in memory.
