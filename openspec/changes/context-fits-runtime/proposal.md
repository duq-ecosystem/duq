## Why

Found on the production installation on 22.12.2026, engine `antigravity`: the owner sent a message and the model
answered that the latest message had not reached it.

An engine adapter of a vendor's CLI gives a fresh session, one that holds none of the earlier messages, the whole
context as one prompt: the summary, the block `<conversation_history>` and the messages after the last answer
(`transcript.Prompt`, `internal/engine/transcript/transcript.go`). The Antigravity CLI passes the model no more than
a fixed number of bytes of a prompt and drops the rest without an error: the runtime's own record of that prompt
shows 204,514 bytes sent by Duq and 191,985 bytes given to the model, followed by `<truncated 12529 bytes>`. The end
of the prompt is the owner's latest message, so it is the part that is lost.

The origin is the one rule that bounds the context. `turns.compact` (`internal/agent/turns.go`) compacts when the
token counts of the latest `model.replied` reach `DUQ_CONTEXT_LIMIT`, and by nothing else. A context under that
number of tokens can be larger than what the runtime passes, and nothing in Duq knows the second bound. Every fresh
session of such a conversation loses its end: after a failed turn, after a session the runtime lost, after a
compaction, after a switch of the engine.

## What Changes

- An engine adapter declares what its runtime carries: `adapter.Adapter.Carries`, which says of a model call whether
  a fresh session of the runtime passes its prompt to the model whole. The Antigravity adapter declares it from one
  constant, the largest prompt in bytes its runtime passes. An adapter that knows no bound declares nothing.
- Before a model call of a turn the core compacts the context when its tokens reach `DUQ_CONTEXT_LIMIT`, as before,
  or when the engine's runtime does not carry the call; and compacts again while the runtime still does not carry
  it. A compaction is the one that exists: one summarising call, one `context.compacted`.
- The second compaction of a turn needs no rule of its own: after the first, no turn is older than the kept ones,
  and `context-compaction` already says that such a compaction summarises every turn before the current one.
- A summarising call is a prompt of a fresh session too. When the runtime does not carry the call of the turns a
  compaction would summarise, the call carries the oldest of them that it does carry; the next compaction of the
  loop takes the rest.
- What cannot be made to fit fails the turn with its reason: a turn whose own messages the runtime does not carry,
  and an oldest turn the runtime does not carry in a summarising call.
- The measure is always the prompt of a fresh session, whether the call will run in one or not: the adapter decides
  that after the agent has built the call, a session can be lost at any call, and a prompt the runtime cut is not
  reported to Duq.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `context-compaction`: when the context is compacted, what a summarising call carries, what fails a turn, what an
  engine adapter declares of its runtime, and the form the limits reach the application in.

## Impact

Code: `internal/engine/adapter` (`Adapter.Carries`), `internal/engine/antigravity` (the constant and the function
declared), `internal/agent` (`Limits.Carries`, the loop of `turns.compact`, the turns `state.summarising` takes),
`cmd/duq/core.go` (one line: the adapter's `Carries` given in `agent.Limits`). `AGENTS.md`: the row of
`internal/engine/adapter`.

Stored: nothing new. A turn may now hold several rows `context.compacted` of the table `events`, each in the form
`context-compaction` states; the journal is still the one place of a summary.

Dependencies: none added, none removed.

Deliberately absent:

- No bound for the Claude Code CLI. Whether it cuts a prompt, and where, is not measured; its adapter declares
  nothing, and its context is compacted by tokens alone, as today. A number is added only with its measurement.
- No bound for the native adapter: it has no session and no transcript; the provider refuses a context it does not
  take, and that refusal fails the turn.
- No cut of a prompt by Duq, no second truncation rule and no mark of a cut: what does not fit is summarised by the
  model or fails the turn.
- No variable of the configuration: the bound is a fact of a vendor's program, as the runtime's error codes are; the
  owner cannot make the runtime carry more.
- No error from the adapter for a prompt above its bound, and no second attempt of a call after such an error: the
  agent measures before it calls.
- No change of `transcript.Prompt`, of the port `engine.Engine`, of `proto/`, or of what a session that is not fresh
  is given.
- No change of `DUQ_CONTEXT_LIMIT` and `DUQ_CONTEXT_KEEP_TURNS`, and no smaller number of kept turns chosen ahead of
  a compaction: the size of a summary is not known before the model has written it.
- No other way of giving a fresh session its history (several prompts, a file, an ACP resource block): each is a
  new mechanism whose bound is as unmeasured as this one was.
