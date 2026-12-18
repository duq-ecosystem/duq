## Why

After `node-link` the bus carries one thing: the inbox, a buffer between two parts of one process. The core puts an
input into NATS only to read it back and append it to the journal, which already is a durable, ordered table with one
row per origin. The buffer is a second store of state beside Postgres (against `A-6`), a container, a dependency and a
network door: the defect that began this line of work was an input put into the inbox past the owner check through
the bus's port. The project owner decided to drop NATS. He also decided that Duq must tell what reached it by its
kind, so that it behaves by the kind of the signal and not by guessing from the text or the origin.

## What Changes

- **BREAKING** NATS leaves the stack: the service `nats`, its volume and `DUQ_NATS_URL`. The journal is the queue of
  inputs: the core appends an accepted input to the journal itself and wakes its runner.
- The port `inbox`, its JetStream adapter, `internal/bus` and the Protobuf message `duq.inbox.v1.Input` are removed.
- Every `input.received` names its kind. Two kinds exist: `message`, a person's message through a channel, and
  `version`, the core's own notice that it came up on a version. The core tells a version's input by its kind, not
  by the prefix of its origin.
- `GET /health` reports `version` and `postgres` only.
- The installer's step `Database and bus` is named `Database`.
- The version is raised to `0.0.0.1`, as a fix of defects of `0.0.0.0`, once for the four changes `secrets`,
  `engine-isolation`, `node-link` and `input-types`: this change raises it and writes its notes.

## What is stored

- No table is added and none is changed. The kind is one more field, `kind`, of the data of an `input.received` in
  the table `events`, beside the channel, the address and the user it already holds. It is kept because the journal
  is the single source of truth of the conversation, and what an input was is a fact of it.
- The stream `DUQ_INBOX` and the volume `nats-data` no longer exist; nothing of them is carried over.

## What is deliberately absent

- No table of its own for the queue: the journal is ordered, durable and unique by origin, which is all the inbox
  gave.
- No other kind. A reminder, a webhook, the outcome of a delegated task and any other signal get their kind, and
  what Duq does with it, in the change of their capability.
- No change of what the model is given for a `message` or a `version`: the texts and the roles stay as they are.
- No priority between kinds and no second runner: turns run one at a time, in journal order.
- No polling and no notification of the database: the part that appends an input wakes the runner in the process,
  and a start reads the journal, as today.
- No reading of a journal written before this change: the installation is made on an empty database.

## Capabilities

### New Capabilities

- `input-types`: every input is a fact of the journal with its kind; the stack has no message broker.

### Modified Capabilities

- `architecture`: how an input becomes a turn; an input of a bus can no longer be invalid.
- `foundation`: the stack's services, the core's configuration, readiness, health and stop; the requirements of the
  bus are removed.
- `telegram-text-turn`, `owner-identity`, `version-greeting`, `install`: the journal in place of the inbox in their
  wording; the installer's step name.

## Impact

- Removed: `internal/inbox`, `internal/inbox/jetstream`, `internal/inbox/inboxtest`, `internal/bus`,
  `proto/duq/inbox`, `internal/gen/duq/inbox`, the dependency `github.com/nats-io/nats.go`, the NATS image of the
  mirror, the NATS of `test/integration`.
- Changed: `internal/agent` (the input is appended directly; the kind), `cmd/duq` (no bus, health), `internal/install`
  (the step's name), `deploy/compose.yaml`, `deploy/.env.example`, `.golangci.yaml`, `proto/buf.yaml`
  (`FILE_NO_DELETE` of the retired message), `docs/architecture.md` (`A-5`, `A-7`, `A-16`, the processes, the stack),
  `docs/capabilities.md`, `AGENTS.md`, `README.md` if it names NATS, `internal/version/VERSION` and
  `internal/version/notes/0.0.0.1.md`.
