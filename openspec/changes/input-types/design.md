## Context

`internal/agent` accepts a message of a channel (`accept`): it resolves the sender, answers a stranger, and puts the
owner's message into the inbox. `greet` puts the input of a version there. `consume` reads the inbox and appends one
`input.received` per input to the journal, where the column `origin` is unique, and wakes the runner. The inbox is
the JetStream stream `DUQ_INBOX`; `cmd/duq` connects to NATS, opens the stream, and reports the connection in
`GET /health`. The state of the agent tells the input of a version by the prefix `version:` of its origin.

## Goals / Non-Goals

**Goals:** one store of state; no broker; an input's kind is a recorded fact; the same behaviour in the chat.

**Non-Goals:** new kinds of input; a different text or role for the model; priorities.

## Decisions

### D-1. The journal is the queue

`accept` and `greet` append the `input.received` to the journal themselves, with the input's origin, and then wake
the runner by the channel `wake` that `consume` used. `journal.ErrDuplicate` means a repeat: it is no error and wakes
nobody. Any other error of the append is returned, so a channel's message is not confirmed and is delivered again.
`consume` and the field `inbox` of the agent are removed; `agent.New` loses the parameter. The check that an input
names a channel the core runs is removed with them: an input now comes only from such a channel or from the core.

Rejected: a table `inbox` in Postgres behind the port. It would hold a row for the moment between two statements of
one process and one database, and would need its own delivery and removal; the journal's unique origin and order
already give exactly once and in order. Rejected: NATS kept for a later need. No capability of the map needs a
broker: nodes and runtimes use gRPC, outside systems use MCP and A2A.

### D-2. The kind

`internal/agent` declares the kinds `message` and `version` as constants of one type. `inputData` gains
`Kind` (`"kind"` in the JSON). `accept` appends `message`; `greet` appends `version`. Reading the journal, the state
takes the last greeted version from an `input.received` of the kind `version` (its origin without the prefix
`version:`), and fails the start with `event <seq>: unknown input kind "<kind>"` for an `input.received` whose kind
is neither, an empty one included. What the model is given is unchanged for both kinds.

### D-3. The stack without NATS

`cmd/duq` reads no `DUQ_NATS_URL`, connects to no bus, and `GET /health` returns `{"version","postgres"}`, 200 when
the ping succeeds. `deploy/compose.yaml` loses the service `nats`, the volume `nats-data` and the variable;
`deploy/.env.example` holds nothing of NATS. `internal/inbox`, its adapter and test package, `internal/bus`,
`proto/duq/inbox` and its generated code are deleted; `proto/buf.yaml` names the deleted file under
`FILE_NO_DELETE`, as `foundation` requires of a retired message. `go.mod` loses `github.com/nats-io/nats.go`.
`test/integration` starts Postgres only. The NATS copy of the mirror is no longer named by any file.

### D-4. The installer

The step `Database and bus` is named `Database`; it does what it did without starting NATS.

### D-5. Import rules

`.golangci.yaml`: the rules of `nats.go` and of `internal/bus` are removed, and `github.com/nats-io` is forbidden in
every package.

## Risks / Trade-offs

- [The core stops between appending an input and waking the runner] → the start reads the journal and runs every
  open turn, as today.
- [The database is unreachable when a message arrives] → the append fails, the message is not confirmed to the
  channel, and the channel delivers it again; this is what an unreachable bus did.
- [A journal of an older installation has inputs without a kind] → the core does not start and names the event;
  the owner decided that the installation is made on an empty database.
