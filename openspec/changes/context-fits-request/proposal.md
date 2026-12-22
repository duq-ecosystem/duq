## Why

A defect, not a capability: the code breaks requirements in force.

- `openspec/specs/context-compaction/spec.md`, `The model gets the summary and the latest turns`: "the core SHALL
  give the model, in every call, the system text of Duq, the latest summary, and the messages of the turns the summary
  does not reach, word for word."
- `openspec/specs/architecture/spec.md`, `Every engine adapter keeps one contract`: "Every engine adapter SHALL answer
  from the request's context: without a session, with a kept or lost session, and in a new engine instance."
- `openspec/specs/telegram-text-turn/spec.md`, `A failed turn stays in the context as it was answered`: "The call
  after a failed turn SHALL NOT continue the engine session of the calls before it: it starts one from the context."

On production, on the engine `antigravity`, the model answered after a failed turn that the owner's latest message
had not reached it. The call after a failed turn builds a new session from the whole context in one request, and the
Antigravity CLI gives the model at most 191,589 bytes of the text of one request: it cuts the rest without an error.
The latest message stands last and is cut first.

The origin is who owns the bound of the context. The engine port is shaped for an engine that keeps no session:
every call carries the whole context, and a runtime's session is a cache (`A-11`). So the context must fit one
request of the engine. Nothing held that: `state.size`, the token counts of the latest `model.replied`
(`internal/agent/events.go`), was compared with `DUQ_CONTEXT_LIMIT` (`state.full`, `internal/agent/context.go`;
`turns.compact`, `internal/agent/turns.go`), one number of tokens of a model's window for every engine, while what
bounds a request is the engine's own and, for the Antigravity CLI, is counted in bytes. On production the limit was
150,000 tokens and a request was cut at about 50,000. The count could not even reach the limit: a request cut to
191,589 bytes reports about 50,000 tokens whatever the journal holds, and the summarising call, which names no
session, would have been cut the same way. The requirement `The core compacts the context at the limit` names that
variable as the bound, so its text is wrong as well.

## What Changes

- The bound of the context is the engine's own. Each engine adapter declares `adapter.Adapter.Fits`: whether the
  context of a request is within what its one request carries, counted in what the adapter sends. `cmd/duq` gives the
  application the measure of the engine it runs on.
- Before a model call of a turn, while one request of the engine does not carry the turn's context, the core
  summarises: the turns older than the latest `DUQ_CONTEXT_KEEP_TURNS`, from the oldest, as many as one request
  carries with the instruction. No call is given a context its one request does not carry. An installation whose
  context is already over the bound is brought under it by the same rule at its next turn.
- A turn that no request of the engine carries with the summary and the instruction fails the turn with
  `context compaction failed: the oldest turn of the context is larger than one request of the engine carries`. It
  is never sent cut.
- **BREAKING** (configuration): `DUQ_CONTEXT_LIMIT` is deleted. A line of it left in an existing `.env` is read by
  nothing.
- Deleted: the variable `DUQ_CONTEXT_LIMIT` in `deploy/.env.example`, `deploy/compose.yaml` and
  `config.ContextLimit`; the type `agent.Limits` and its field `Tokens`; `state.size` and its two assignments;
  `state.full`. `agent.Limits.KeepTurns` becomes `agent.Parts.KeepTurns`.

Stored: nothing new. The summary stays the row `context.compacted` of the table `events`, as
`context-compaction` states. Deliberately absent: a prompt cut or given in several requests, a second attempt of a
request, a bound in the configuration, a count of tokens made by Duq, a bound of what a tool's result or a step adds
to a turn.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `context-compaction`: the text of the requirements that name `DUQ_CONTEXT_LIMIT` and the token count as the bound.
- `prompt-cache`: two scenarios and one sentence that state the size of the context in tokens, which nothing reads.
- `foundation`: the list of the bounds the core reads loses `DUQ_CONTEXT_LIMIT`.

## Impact

Code: `internal/agent` (`turns.go`, `context.go`, `events.go`, `agent.go`), `internal/engine/adapter`,
`internal/engine/antigravity`, `internal/engine/claude`, `internal/engine/native`, `cmd/duq` (`core.go`,
`engine.go`), `deploy/.env.example`, `deploy/compose.yaml`, `AGENTS.md`.

The owner observes: on the engine `antigravity` a conversation is summarised when its context reaches 191,589 bytes
of text, about a third of where `DUQ_CONTEXT_LIMIT` stood; on `claude` and `native` at 150,000 bytes. Production is
over the bound now: its next turn summarises before it answers.
