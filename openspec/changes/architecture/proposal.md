# Proposal

## Why

The code grew around its first capability: the model session lives on a node, the conversation lives inside a vendor
runtime, and the turn queue, the Telegram client and the bus are wired to each other directly. The target is one
agent whose core owns everything that makes it Duq (the journal, the context, the order of turns) and reaches
everything else through a small set of interfaces, so that every later capability is a thin slice that adds an
adapter or extends a port instead of reshaping the core.

## What Changes

- **The core owns the conversation.** Every fact of a turn is appended to one journal, the table `events`. The
  context of the next model call is assembled from the journal by the core. The session of a model runtime is a cache
  of that context: when it is lost, the core gives the runtime the context again and the owner notices nothing.
- **BREAKING: the model runtime runs next to the core, not on a node.** The core starts the runtime as its child
  process. The node keeps its information request, its readiness notification and its installer, and runs no model.
  The bus messages `TurnCommand`, `TurnAccepted`, `TurnDelta`, `TurnDone`, `NodeReady` and the stream `DUQ_TURNS` are
  removed.
- **One inbox.** Everything that starts a turn is first put into one durable queue on the bus, the stream
  `DUQ_INBOX`. One consumer moves each input into the journal; turns run one at a time, in journal order.
- **Ports.** Seven interfaces are declared, each in its own package with its adapters below it: `engine`, `channel`,
  `journal`, `inbox`, `memory`, `tools`, `tasks`. `engine`, `channel`, `journal` and `inbox` get their first adapter
  in this change (Antigravity CLI, Telegram, Postgres, JetStream). `memory`, `tools` and `tasks` are declared only;
  their first adapters arrive with their own capabilities.
- **The engine port is shaped for an engine without sessions.** A call gives the engine the system text and the
  messages of the context and returns the model's next message with the token counts the runtime reports. The built-in
  tools and the system text of the vendor runtime are replaced: the runtime gets Duq's system text and no tools.
- **The application layer** (`internal/agent`) holds the turn loop and the context assembly and imports ports only.
  The composition roots move into the programs `cmd/duq` and `cmd/duq-node`; `internal/core` and `internal/node`
  are removed.
- **The repository holds the product only.** Generated agent skills and archived changes are no longer tracked; the
  `systemctl` double moves next to the other doubles; the Antigravity adapter is named `antigravity`.
- **Engine sign-in.** `duq login` runs the sign-in of the configured runtime inside the core's container.
- **Checks.** The linter enforces the layers and bounds the size of interfaces and functions; a test fails when a
  scenario of a spec has no Go test of its name; a channel conformance suite joins the engine conformance suite.
- **Documents.** `docs/architecture.md` and `docs/capabilities.md` are rewritten to the target architecture;
  `AGENTS.md` and `README.md` follow the new layout and setup.

What is stored:

| Store | Holds | Why it exists |
|---|---|---|
| Table `events` | Every input, every start and end of a turn, every model message, every delivery | The single source of truth of the conversation (A-6, A-7); the context and the state of every turn are derived from it |
| Stream `DUQ_INBOX` | An input between its acceptance and its append to the journal | The one durable entrance for everything that starts a turn |
| Volume `engine-data` | The runtime's own files: its sign-in and its sessions | The runtime keeps them; the core never reads them |

The tables `turns` and `sessions` are dropped.

Deliberately absent:

- Compaction of the context. The vendor's own compaction is switched off; a conversation that outgrows the model's
  window fails its turn with the runtime's error until the capability `context-compaction` exists.
- Tools, the MCP client and server, tool search, A2A, long-term memory, telemetry, streaming of the answer. Each is
  its own capability.
- Projection tables. The state of turns is folded from the journal in memory at start.
- Snapshots, subscriptions and optimistic concurrency on the journal: there is one reader and no competing writer of
  the same turn.
- The owner's conversation held before this change: the dropped tables are not converted, the first message after
  deployment starts the conversation anew.
- A retry of an interrupted turn: a turn that was running when the core stopped fails.
- Adapters other than the Antigravity CLI.

## Capabilities

### New Capabilities

- `architecture`: the journal, the inbox, the turn loop of the core, the contracts of the engine and channel ports
  with their conformance suites, the engine sign-in, and the mechanical checks that hold the layers and tie scenarios
  to tests.

### Modified Capabilities

- `telegram-text-turn`: the turn runs in the core's own engine instead of on a node; inputs go through the inbox; a
  lost runtime session no longer loses the conversation; a core restart fails the running turn; the node-related
  requirements and the progress messages on the bus are removed.
- `foundation`: the stack mounts the runtime into the core's container; the node reads no engine configuration; the
  linter rules follow the new layers; a bus message can be retired.

## Impact

- Code: `internal/turns` and `internal/telegram` are replaced by `internal/agent`, `internal/channel/telegram`,
  `internal/journal/postgres`, `internal/inbox/jetstream`; `internal/engine` changes its interface and its adapter is renamed
  to `internal/engine/antigravity`; `internal/core` and `internal/node` move into `cmd/duq` and `cmd/duq-node`;
  `internal/bus` changes; new `internal/dialog`, `internal/memory`, `internal/tools`,
  `internal/tasks`.
- Contract: `proto/duq/node/v1/turn.proto` is deleted; `proto/duq/inbox/v1/input.proto` is added.
- Database: migration `0002` creates `events` and drops `turns` and `sessions`.
- Deployment: `Dockerfile` (base image with the C library, the engine directory), `compose.yaml` (runtime mount,
  volume `engine-data`), `.env.example` (`DUQ_ENGINE`, `DUQ_ENGINE_MODEL`, `DUQ_ENGINE_RUNTIME` replace
  `DUQ_ENGINE_NODE` and the three `DUQ_NODE_ENGINE*`), `README.md` (one sign-in command).
- Production: the runtime is signed in once inside the core's container; the stream `DUQ_TURNS` is deleted by hand.
- Dependencies: none added, none removed.
