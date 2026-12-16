## Why

The context of a model call grows with every turn and has no bound: a long conversation ends in a call the model
refuses. The owner must never have to start a new conversation, and compaction must not be left to a vendor's
runtime (`A-1`, `A-11`). Duq therefore summarises the old part of its conversation itself, the way agents commonly do.

## What Changes

- Before every model call the core measures the context by the token counts the engine reported for the latest call.
  At the limit it asks the model, in one call, to summarise the old part of the conversation, records the summary in
  the journal, and from then on gives the model the system text, the summary and the latest turns word for word.
- The next compaction summarises the previous summary together with what has accumulated since.
- A summary that cannot be built fails the turn with its cause. There is no other path.
- The engine port gains the summary as a field of a call; every adapter gives it to its runtime. The Antigravity
  adapter gives it in a new session.
- Production is deployed by the install script of the commit, so that a new configuration variable reaches an
  existing installation the same way everywhere.

## What is stored

- One new event type in the table `events`, `context.compacted`: the summary, the turn it reaches through, and the
  token counts of the summarising call. It exists because the summary is a fact of the conversation: the context of
  every later call is built from it, and it must survive a restart.
- Two variables in `.env`: `DUQ_CONTEXT_LIMIT` and `DUQ_CONTEXT_KEEP_TURNS`.

No table is added and no event is changed or deleted: the summarised messages stay in the journal.

## Deliberately absent

- Compaction by the vendor's runtime; it stays switched off.
- Long-term memory and search over the journal as sources of the context.
- A command or a message that tells the owner a compaction happened, and a command that starts one.
- A token counter of Duq's own: the size of the context is what the engine reported.
- Summarising by another model or another engine than the one that answers.
- Trimming of a single oversized message, and compaction inside a turn with tools: there are no tools yet.

## Capabilities

### New Capabilities

- `context-compaction`: a conversation of any length continues; the old part is summarised by Duq itself.

### Modified Capabilities

- `architecture`: the context of a call, the form of journal events, and the engine conformance suite gain the summary.
- `foundation`: production is deployed by the install script.

## Impact

- `internal/engine` (`Request.Summary`), `internal/engine/antigravity`, `test/doubles/antigravity`,
  `test/conformance`.
- `internal/agent`: the compaction, the event, the state; the file `compaction.md`.
- `cmd/duq` configuration, `compose.yaml`, `.env.example`, `deploy/deploy.sh`, `.gitignore`.
- `docs/capabilities.md`, `AGENTS.md`.
- No new dependency, process or table.
