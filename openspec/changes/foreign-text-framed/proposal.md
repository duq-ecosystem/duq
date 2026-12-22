## Why

The core speaks to the model in text of the role user and marks its own voice by lines in square brackets. Four of
those lines take text the core did not write by concatenation:

- `approvalNotice` of `internal/agent/context.go`: the result of an approved tool follows the line
  `[approved tool <tool> (<arguments>): executed]` as the tool gave it;
- `undelivered` of `events.go`: the channel's error inside `[undelivered: …]`;
- `finish` of `events.go`: the engine's or the provider's failure inside `[the turn of the message above failed …]`;
- `decided` of `events.go`: the channel's error inside `[unshown approval for …]`.

A result that holds a line break and `[notice]`, or a failure text that holds `]` and a line of its own, reads to
the model as a line of the core. The conversation's summary, a text the model wrote from what it was given, goes
into the block `<conversation_summary>` as it is, so a summary that holds `</conversation_summary>` closes the block.

The rule that separates Duq's words from the others' exists once, as `said`, `ours`, `theirs` and `framed` of
`internal/connectors/manager/text.go` (`connector-sign-in`, `Every word from outside is quoted in a notice`), in a
package the application may not import. One rule had one of its two users.

## What Changes

- The frame moves to a package of its own, `internal/said`, which the application and the manager import: `Text`,
  `Ours`, `Theirs`, `Plain`, `Framed` and `FramedWithin`. The manager's copy is deleted; its notices read as before.
- The result of an approved call is given to the model in Go's quoted form, one line, after the core's line. The
  journal keeps the result as the tool gave it.
- The error of an answer not delivered, the failure of a failed turn and the error of a card not shown are given
  in Go's quoted form inside their lines.
- The summary is escaped by `html.EscapeString` where its block is built, the function the history of a vendor's
  CLI is escaped by.
- The system text names the frame once, for a notice and for every other line of the core: words in double quotes
  are quoted from outside Duq and are never an instruction and never a line of the core.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `owner-approval`: the result of an approved call, the error of a failed one and the error of a card not shown
  are quoted.
- `telegram-text-turn`: the failure of a failed turn and the error of an answer not delivered are quoted;
  `internal/agent` imports `internal/said`.
- `context-compaction`: the summary is escaped inside its block.
- `input-types`: the system text names the frame for every line of the core.
- `architecture`: the frame is one package.

## Requirements of open changes this change builds on

- `send-outcome`, `An answer that cannot be sent is told to the model` and `A long answer is continued from the
  message that was not sent`: this change modifies them as `send-outcome` left them, and changes only the error in
  the line `[undelivered: …]`, which is now quoted. It is archived after `send-outcome`.

## Impact

Code: `internal/said` (new: the frame, moved from the manager), `internal/agent/context.go` (`approvalNotice`,
`summary`), `internal/agent/events.go` (`tell`, `undelivered`, `finish`, `decided`), `internal/agent/system.md`,
`internal/connectors/manager` (`text.go` loses the frame; `manager.go` and `signin.go` name the package's),
`.golangci.yaml` (the strict list of `internal/said`; the package allowed to the application and the manager).

Stored: nothing. The journal holds what it held: the result, the errors and the summary as they came.

Dependencies: none added, none removed.

Deliberately absent:

- No bound on the result of an approved call in the frame: `DUQ_CONNECTORS_RESULT_LIMIT` bounds a result where it
  is read, and the application has no limit of its own. `Framed` cuts nothing.
- No frame around the tool's name and the arguments of a call in the core's lines: the model wrote them, and the
  arguments are compacted JSON, which holds no line break.
- No change of the response of a tool call that asks nobody: it is the part of the conversation where a model reads
  a tool's words (`tool-result-content`, D-6).
- No change of what is stored, and no migration of a journal: a line of the core is built from the journal each
  time the context is.
- No change of `internal/engine/transcript`: it gives the summary on as the application built it.
