## Why

A defect of `context-fits-request`, by the rule of `AGENTS.md` "Each constant has exactly one source".

That change gave each engine adapter the bound of its one request. For `antigravity` the bound is measured: the
Antigravity CLI gives the model at most 191,589 bytes of the text of one prompt request. For `claude` and `native`
the adapters hold `requestBytes = 150_000`, a figure measured from nothing: it is the number the deleted variable
`DUQ_CONTEXT_LIMIT` had on one installation, 150,000 tokens, read as bytes. The requirement it wrote,
`context-compaction is built of these packages`, states the same figure: "`claude` and `native` 150,000".

The origin is that the bound of these two engines is not the adapter's. Neither the Claude Code CLI nor a chat
completion provider bounds one request by a number of its own: what bounds it is the context window of the model
the request is sent to, and the model is named in one place, `internal/models/models.json` (`A-22`). A fact about a
model kept as a constant of an adapter is a second source that follows no change of the table: both levels of both
adapters name models whose window is 1,000,000 tokens, and the adapters summarise a conversation at 150,000 bytes.

## What Changes

- The table of models states, for a model whose engine is bounded by it, its context window and its longest answer,
  in tokens, each as the provider's documentation publishes it (`design.md` cites the pages).
- An engine adapter declares two things in place of the predicate `Fits`: `Text`, the bytes of the text it sends for
  the context of a request, and `RequestBytes`, the most bytes of that text one request carries on a model.
  `antigravity` answers with its measured constant. `claude` and `native` answer with what the model's window
  carries, `adapter.Window.RequestBytes`: the window less the longest answer, read as bytes, because a token is at
  least one byte of text. `adapter.Adapter.Fits` is the one rule that compares the two, for every adapter.
- `claude` counts the system text as well: it is part of the request and of the window.
- The core fails at its start when the table states no window for the model of an engine bounded by one.
- Deleted: the constant `requestBytes` of `internal/engine/claude` and of `internal/engine/native`, and the functions
  `Fits` of the three adapters.
- **BREAKING** (the form of `models.json`): the levels move under `levels`, beside the new `windows`.

Stored: nothing. Deliberately absent: a count of tokens made by Duq, a tokenizer, a call of a provider's
count-tokens endpoint, a ratio of bytes to tokens, a window of a model of `antigravity`, a variable that sets a
bound, a count of the tool definitions and of the frame of a message, a bound of what the tool calls of one step add
to a turn.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `context-compaction`: the requirement that states the bound of each adapter as a constant.
- `architecture`: the form of the table of models, which now states the windows.

## Requirements of open changes this change builds on

`context-fits-request`, unarchived on `master`, modifies `context-compaction is built of these packages`; this change
modifies its text and is archived after it. No open change modifies `The table of models is read by one package`.

## Impact

Code: `internal/models` (`models.json`, `models.go`), `internal/engine/adapter`, `internal/engine/antigravity`,
`internal/engine/claude`, `internal/engine/native`, `cmd/duq` (`core.go`), `docs/architecture.md` (`A-22`),
`AGENTS.md`.

The owner observes: on `claude` a conversation is summarised when the text of its context reaches 872,000 bytes, on
`native` 606,784 bytes, in place of 150,000 bytes on both; on `antigravity` nothing changes. On `native`, which is
paid by the token, a call carries up to that much text.
