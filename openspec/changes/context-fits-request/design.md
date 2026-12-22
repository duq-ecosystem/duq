## Context

`engine.Request` carries the whole context of a call (`A-11`). An adapter with sessions sends a kept session the
messages after the last answer, and a new one `transcript.Prompt(req, true)`: the summary, the history and the
messages after the last answer, as one request. The core names no session after a failed turn (`state.finish`), after
a compaction (`state.compact`), after a stop that cut a turn (`ledger.load`), and in every summarising call
(`state.summarising`); a session of another engine is unknown to the engine the core was switched to. In each of
these the whole context is one request.

## The measurements

The bound of one request of the Antigravity CLI 1.5.32, measured in the container of the service `engine` with the
model of the level `default`, by probe sessions that went through nothing of Duq:

| Text of one request, bytes | What the model was given |
|---|---|
| 191,589 | whole |
| 191,590 | all but the last byte of the runtime's own trailer, with the runtime's note of a truncation |
| 191,985 and 191,986 | the adapter's text cut at byte 191,985 |
| 250,473 in three blocks | cut at the same byte: the bound is of the request, not of a block |

A request the runtime cuts is answered without an error.

The journal of production on 22.12.2026, read only: 210 turns, 24 of them failed, 17 engine sessions, no
`context.compacted`. `DUQ_CONTEXT_LIMIT` was 150000. The first call of each new session reported 50,048, 50,217,
50,333 and 51,516 input tokens with no cache read while the journal grew: the count of a cut request stays where the
cut is. The largest `tool.executed` held 100,038 bytes of a tool's answer.

Not measured: a bound of the Claude Code CLI's own; any other model or version of the Antigravity CLI.

## Structure

| Name | What changes | Decision |
|---|---|---|
| `adapter.Adapter.Fits` | New field: whether the context of a request is within what one request of the adapter carries | D-1 |
| `antigravity.Fits`, `claude.Fits`, `native.Fits`, each with its constant `requestBytes` | New: the adapter's measure and bound | D-2 |
| `agent.Parts.Fits`, `agent.Parts.KeepTurns` | In place of `agent.Limits`; `New` refuses parts without `Fits` | D-1 |
| `turns.fit` | New: compacts until the turn's request fits, appending each summary | D-3 |
| `turns.compact` | One summary, no longer conditional | D-3 |
| `state.summarising` | Takes the measure; of the turns it may summarise, takes from the oldest as many as fit | D-3 |
| `state.size`, `state.full`, `agent.Limits`, `config.ContextLimit`, `DUQ_CONTEXT_LIMIT` | Deleted | D-1 |
| `program.readCoreEngine` | Also returns the adapter's `Fits` | D-1 |

No package, port method, table, message of `proto/`, variable or library is added. The measure of an adapter with a
runtime runs in the core's process: it is a function of the request, and the adapter's package is linked into the
core through `internal/engine/registry`.

## Decisions

- **D-1 The engine adapter owns the bound.** What one request carries is a fact of the adapter's runtime or provider
  and is counted in what the adapter builds, which no other package knows. So the adapter declares a predicate,
  not a number: a number apart from its measure could be compared by nobody. The core runs on one engine from
  start to stop (`/engine` restarts the stack on another), so `cmd/duq` reads the measure of `DUQ_ENGINE` once.

  *Rejected:* a number in `models.json`. The bound of the Antigravity CLI is the CLI's, not a model's, and the table
  would need a number for every level and adapter, most of them measured by nobody.

  *Rejected:* a method of the port `engine.Engine`. The client of an engine with a runtime would carry the whole
  context over gRPC to have it measured by a function the core already holds.

  *Rejected:* the token count the engine reports. It is known only after a call and counts what the model was given:
  of a request the runtime cut, the count after the cut.

- **D-2 The unit is bytes of the text the adapter sends.** It is the one size the core can know before a call.
  `antigravity`: the text of `transcript.Prompt(req, true)`, at most 191,589, the measured figure.
  `claude`: the same text, at most 150,000. `native`: the contents of the messages of the request and the arguments
  of their tool calls, at most 150,000. For `claude` and `native` 150,000 is the bound the context had,
  `DUQ_CONTEXT_LIMIT`, counted in bytes: a text of that many bytes is at most that many tokens, so neither is given
  more than before. Each constant has a comment that says where its figure comes from.

- **D-3 One rule: the core compacts until the request fits.** `turns.fit` asks the measure of the turn's request
  before the model call and, while it does not fit, has `turns.compact` summarise and appends the summary.
  `state.summarising` chooses among the turns the rule of `DUQ_CONTEXT_KEEP_TURNS` already names, the oldest first,
  the longest run whose summarising request fits; it fails when not even the oldest does, or when no turn stands
  before the current one. Every round summarises at least one turn, so the rounds end. A context that grew by one
  turn takes one round; a context far over the bound, as production's is, takes as many as it needs, by the same
  rule.

  *Rejected:* giving a prompt as several requests: a second path beside the one the port states.

  *Rejected:* keeping the session of a failed turn. The requirement in force forbids it, and what the runtime's
  session holds of a prompt that failed is unknown to the core; a compaction and a switch of the engine build a new
  session as well.

## Risks

- **A turn larger than one request fails every later turn** until the engine is switched to one that carries it:
  the turn's messages are one unit of the context, and nothing bounds what the tool calls of one step add to it
  (`DUQ_CONNECTORS_RESULT_LIMIT` bounds one result). It is told by name and never sent cut. Bounding what a step adds
  is another change.
- **A conversation on `antigravity` is summarised at about a third of where it was meant to be**, and one on
  `claude` or `native` at 150,000 bytes instead of 150,000 tokens.
- **The bound of the Antigravity CLI is one version's fact.** A later version may carry less; nothing tells Duq.
