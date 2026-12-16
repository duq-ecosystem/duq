## Context

The core assembles the context of every call from the journal (`internal/agent`, `state.context`) and gives it to the
engine with the session of the latest answer. The engine port is shaped for an engine without sessions; the
Antigravity adapter continues the named session, or builds a new one from a `<conversation_history>` block. The
vendor's own compaction is switched off. The approach is the common one of coding agents: a threshold, one
summarising call, then the summary plus the latest messages word for word, and a summary of the summary next time.

## Goals / Non-Goals

**Goals:** a bounded context; the summary as a fact in the journal; one path, failing loudly; nothing vendor-bound.

**Non-Goals:** a tokenizer; memory; search; notifying the owner; compaction inside a turn with tools.

## Decisions

### D-1 The size of the context

`state.size int64` is `usage.input_tokens + usage.output_tokens` of the latest `model.replied` after the latest
`context.compacted`; a `context.compacted` sets it to zero. It is what the next call will carry, less the new
message. The core counts no tokens itself: there is no tokenizer common to the engines. Alternative rejected: counting
characters, which is a second, disagreeing measure.

### D-2 Configuration

`DUQ_CONTEXT_LIMIT` (tokens, integer above zero) and `DUQ_CONTEXT_KEEP_TURNS` (integer, zero or more) join the
configuration of `cmd/duq` as required variables, checked for their ranges at start, are passed through by `compose.yaml` with `${…:?}`, and are listed
in `.env.example` as `DUQ_CONTEXT_LIMIT=150000` and `DUQ_CONTEXT_KEEP_TURNS=10`. The installer needs no change: it
writes every line of `.env.example` an existing `.env` lacks. `agent.New` gains the two values as a struct, before its channels:

```go
// Limits bound the context of a model call.
type Limits struct {
	// Tokens is the size of the context at which it is compacted.
	Tokens int64
	// KeepTurns is the number of latest turns a compaction leaves word for word.
	KeepTurns int
}
```

### D-3 The compaction

`state.context` becomes a list of entries, each a message with the `seq` of its turn, so that the messages of a turn
can be told apart; `state.summary string` holds the latest summary. In `Agent.step`, after `turn.started` and before
the model call, when `state.size >= Limits.Tokens`:

1. The turns in the context that started before the current one are taken in order. The cut is before the
   `KeepTurns` latest of them; when that leaves nothing before the cut, the cut is after the last of them.
2. One call: `engine.Request{System: system, Summary: state.summary, Messages: <messages before the cut> + one user
   message with the instruction, Session: ""}`.
3. An error finishes the turn with `context compaction failed: <cause>`; `step` returns. An adapter returns a reply
   without text as an error, so the core does not check for one.
4. Otherwise `context.compacted` is appended with the turn of the current turn and the data
   `{"summary": <text>, "through": <seq of the last turn before the cut>, "usage": <usage of the call>}`, and the
   line `context compacted` is logged with `request_id`.

Folding `context.compacted` sets `state.summary`, removes the context entries of turns up to `through`, clears
`state.session`, and sets `state.size` to zero. The model call of the turn then runs as before, with
`Summary: state.summary`. A core that stops during a compaction leaves a started turn without an end; the next start
fails it as it fails any such turn.

The instruction is the file `internal/agent/compaction.md`, embedded like `system.md`:

```
Summarise the conversation above.
Write the summary for yourself: you will continue this conversation knowing only the summary and the messages that
follow it. Keep what your owner asked for and what was answered or done, every decision, every fact, name, number and
date your owner gave, your owner's preferences, and everything that is still open. Leave out greetings and repetition.
When the conversation starts with an earlier summary, carry over everything in it that still holds.
Write in the language of the conversation. Answer with the summary only.
```

Alternative rejected: a system text of its own for the summarising call; the Antigravity adapter restarts the runtime
for another system text.

### D-4 The engine port

```go
type Request struct {
	System string
	// Summary is the summary of the conversation before Messages, or empty.
	Summary  string
	Messages []dialog.Message
	Session  string
}
```

The Antigravity adapter: in a session that does not hold the earlier messages, the first block of the prompt is
`<conversation_summary>\n<summary>\n</conversation_summary>` when the summary is not empty, then the history block
when there are earlier messages, then the messages after the last model message. A continued session gets neither.

### D-5 The engine double

- It keeps the summary block of a session with the session's user messages.
- `!summary` answers `echo: ` and the summary of the session, or `echo: none`.
- `!usage <n>` answers `echo: !usage <n>` with the usage of `<n>` input tokens and 10 output tokens.
- A message whose first line is `Summarise the conversation above.` answers `summary: ` and, joined by `|`, the
  summary of the session when it has one, then its earlier user messages; with the usage 100 and 10. When one of
  those messages is `!unsummarisable` it fails as `!fail` does; when one is `!blank` it answers with an empty text.

### D-6 Deployment

`deploy/deploy.sh` keeps its checks, `git fetch`, `git merge --ff-only` and the two `curl` verifications. In place of
`docker compose pull`, `up`, `cp` and `duq-node install` it runs
`DUQ_IMAGE="${DUQ_IMAGE%:*}:$H" DUQ_DIR="$PWD" sh ./install.sh </dev/null`. `.gitignore` gains `/duq` and
`/duq-node`, which the installer puts into the install directory.

### D-7 Documents

`docs/capabilities.md`: `context-compaction` in progress, then done. `AGENTS.md`: the row of `internal/agent` names
the compaction; the row of `deploy/deploy.sh` stays true. `docs/architecture.md` needs no change: `A-1` and `A-11`
already say it.

## Risks / Trade-offs

- [The runtime reports a usage that is not the size of the whole context] → the limit is never reached or reached at
  once. Observed on production: 1971 input tokens for the first call and 2284 for the second of one session, so the
  count is of the whole context.
- [The kept turns alone are over the limit] → every turn compacts until the large turns are summarised; a context the
  model cannot take fails the turn with the engine's error.
- [A summary loses a detail] → the journal keeps every message; nothing is deleted.

## Migration Plan

The pipeline deploys the commit with the new `deploy/deploy.sh` of that commit, whose installer adds the two
variables to the `.env` of the production server. Rollback: revert the commit; the two variables stay unused.
