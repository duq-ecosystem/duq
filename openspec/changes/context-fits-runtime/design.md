## Context

`engine.Request` carries the whole context of a call: the system text, the summary's block and the messages
(`A-11`: the port is shaped for an engine that keeps no session). An adapter of a vendor's CLI keeps a session of
its runtime as a cache of that context. In a kept session it gives the runtime the messages after the last answer;
in a fresh one, `transcript.Prompt(req, true)`: the summary's block, `<conversation_history>` of the earlier
messages with their tool parts, and the messages after the last answer, each one text.

Whether a session is fresh is decided inside the adapter, after the agent has built the request: `runtime.open` of
`antigravity` opens a new session when the runtime answers `session/load` with "session not found", and `timed` of
`claude` starts a new session when the CLI lost the one named. The agent names no session after a failed turn and
after a compaction (`state.fail`, `state.compact`), and after a switch of the engine the session named is another
runtime's.

`turns.compact` asks one question before the model call of a turn: `ledger.full(limits.Tokens)`, the token counts of
the latest `model.replied` against `DUQ_CONTEXT_LIMIT`.

## What was measured

On the production installation, engine `antigravity`, on 22.12.2026, one prompt of a fresh session, read from the
runtime's own record of the session:

- Duq sent a prompt of 204,514 bytes;
- the model was given its first 191,985 bytes, followed by `<truncated 12529 bytes>`; 191,985 and 12,529 are
  204,514 together;
- the runtime reported no error, and the prompt was answered: the model said that the latest message had not
  reached it;
- the context was under `DUQ_CONTEXT_LIMIT`, so nothing was compacted.

Inferred from that one case, not measured:

- that the bound is a fixed 192,000 bytes: 191,985 is 15 bytes short of it, and nothing shows what the 15 bytes are
  (the end of a block, a character kept whole, text the runtime adds);
- that the bound counts the texts of all the blocks of a prompt together, and not each block;
- that the bound does not depend on the model, on the account's tier or on the version of the CLI.

Not measured at all: the Claude Code CLI.

The first task of this change measures what the constant needs (D-2). It is taken as `runtime-recorded` took its
recordings: on the production installation, from what the runtime itself wrote, with no program of Duq and no
program of the measurement speaking to the runtime; the version of the CLI is written beside the figures here.

## Structure

No package, port, table, variable of the configuration, message of `proto/` or library is added.

| Name | What changes | Decision |
|---|---|---|
| `adapter.Adapter.Carries` | New field, `func(engine.Request) bool`: whether a fresh session of the runtime passes the prompt of the request to the model whole; nil for an adapter that knows no bound | D-1 |
| `antigravity.promptLimit` | New constant: the largest prompt, in bytes, the Antigravity CLI passes to the model whole; its comment names the measurement | D-2 |
| `antigravity.carries` | New: the bytes of the texts of `transcript.Prompt(req, true)` together are `promptLimit` or fewer; declared as `Carries` in `Adapter()` | D-1, D-2 |
| `agent.Limits.Carries` | New field of the same type; nil for an engine that names no bound | D-3 |
| `turns.compact` | A loop: while the context is full or the turn's call is not carried, one compaction, whose `context.compacted` it appends itself; `step` no longer appends the summary | D-4 |
| `state.summarising` | Takes the question of what is carried; of the turns it would summarise it takes the oldest whose call is carried | D-5 |
| `cmd/duq/core.go` | `agent.Limits` gets the `Carries` of the adapter `DUQ_ENGINE` names | D-3 |

`internal/agent` still imports `internal/engine` and no adapter: it is given a function. `cmd/duq` already holds
the adapter's declaration when it builds the engine, and the declaration is compiled into the core whether the
engine runs in the core or behind `internal/engine/remote`, so nothing crosses gRPC. `claude` and `native` are not
touched. `transcript` keeps its one function.

## Decisions

- **D-1 The adapter answers a question; it does not give a number.** What a fresh session is given is the
  adapter's own text: its escapes, its elements, its blocks. A number handed to the agent would need the agent to
  measure that text by a second rule of its own, which would drift from the first. So the adapter declares
  `Carries(engine.Request) bool`, built of its own prompt and its own constant, and the agent asks it.

  *Rejected:* `engine.ErrPromptTooLarge` returned by `Step` and a compaction after it: a call made to learn that
  it should not have been made, and a second attempt over it. *Rejected:* a method on the port `engine.Engine`:
  every engine, the remote one and the doubles would answer a question only one runtime has.

- **D-2 One constant, with its measurement.** `promptLimit` is the largest prompt task 1.1 sees pass whole; the
  figure this design expects is 192,000 bytes or a few bytes under it. `carries` counts the bytes of the texts of
  the prompt's blocks together. If task 1.1 shows the bound is counted another way (each block, or with text the
  runtime adds), the implementer stops and reports: the change is corrected before code.

- **D-3 The bound reaches the agent with the other limits.** `cmd/duq` gives `agent.Limits{Tokens, KeepTurns,
  Carries}`. A nil `Carries` is an adapter's statement that it names no bound, as a nil `RuntimeSignIn` is its
  statement that its runtime has no sign-in; it is not a default.

- **D-4 The measure is the fresh session's prompt, at every call.** Before the model call of a turn `compact`
  asks `Carries` of `ledger.request(seq)`, whatever session the request names. While the context is full or the
  call is not carried, it makes one compaction by `summarising(seq, KeepTurns, …)`, appends its `context.compacted`
  and asks again. The fold of `context.compacted` sets the size to zero, so only the first compaction of a turn can
  be one for tokens. The loop ends: each compaction summarises at least one turn, and `summarising` fails when no
  turn before the current one is left.

  The second compaction of a turn uses the rule that exists: after the first, the turns left are the kept ones,
  none is older than the `KeepTurns` latest, and `summarising` then takes every turn before the current one.

  A journal that refuses a `context.compacted` still stops the core; a summarising call that fails still fails the
  turn, and the summaries appended before it in that turn stay, each a true summary of what it reaches.

  *Rejected:* fewer kept turns computed ahead: the size of the summary is not known before the call.

- **D-5 A summarising call fits too.** Its prompt is the previous summary, the history of the turns it summarises
  and the instruction as the last message; cut by the runtime, it loses the instruction. `summarising` takes, of
  the turns its rule names, the longest run from the oldest whose call `Carries` accepts, and returns the last of
  them as `through`. The call sizes are known before the call: the previous summary is in the journal.

- **D-6 What cannot fit fails the turn, in the owner's words.** Two cases, both returned by `summarising`, both
  shown as `Turn failed: ` and the text:
  - no turn started before the current one, and the call is not carried:
    `this turn is larger than the engine's runtime takes.`
  - the summarising call of the oldest turn alone is not carried:
    `the oldest turn of the conversation is larger than the engine's runtime takes.`

  The existing error of `summarising`, `the context holds no turn before turn <n> to summarise`, stays for a
  context that is full by tokens with no earlier turn.

  After the first case the failed turn is an earlier turn of the next one and is summarised then. The second case
  repeats at every later turn until the owner changes the engine: see Risks.

## Risks

- **The Antigravity engine compacts much earlier than `DUQ_CONTEXT_LIMIT`.** 192,000 bytes of transcript are a
  fraction of 150,000 tokens, fewer still for a conversation in a script of two bytes a letter. With this change a
  conversation on `antigravity` is compacted at about that size at every turn that crosses it, and a compaction
  drops the runtime's session and its prompt cache. It is the price of the latest message never being lost.
- **A turn larger than the bound stops the conversation on that engine** (D-6, second case): a turn with tool
  results that together exceed what the runtime takes cannot be summarised by that runtime. Nothing in this change
  shortens a tool's result in the history; what Duq does with such a turn is the project owner's decision.
- **The constant is one vendor's fact of one version.** A later CLI may carry more or less; nothing tells Duq. The
  version measured is written in this design.

## Libraries

None. The measure is `len` of the adapter's own prompt.
