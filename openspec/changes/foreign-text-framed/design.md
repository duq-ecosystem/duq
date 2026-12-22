## Context

`internal/connectors/manager/text.go` held the type `said`: a text in pieces, `ours` and `theirs`, with `framed`,
which writes every piece of theirs by `strconv.Quote` and cuts a text longer than a limit inside the quotes. The
manager's notices are built from it. The application builds four lines of its own with `fmt.Sprintf` and `%s` and
one block with `+`; depguard forbids it the manager's package (`A-3`).

## Structure

One package is added: `internal/said`. It imports the standard library only (`fmt`, `math`, `strconv`, `strings`,
`unicode/utf8`) and is imported by `internal/agent` and `internal/connectors/manager`. No port, table, variable or
library is added.

| Name | What changes | Decision |
|---|---|---|
| `said.Text`, `said.Piece`, `said.Ours`, `said.Theirs` | The manager's `said`, `piece`, `ours`, `theirs`, moved and exported | D-1 |
| `said.Text.Plain` | The manager's `plain`, moved | D-1 |
| `said.Text.FramedWithin` | The manager's `framed(limit)`, moved unchanged | D-1 |
| `said.Text.Framed` | New: the text framed whole, `FramedWithin(math.MaxInt)` | D-2 |
| `manager` `text.go` | Loses the frame; `manager.go`, `signin.go` name `said.Text`, `said.Ours`, `said.Theirs`, `FramedWithin`, `Plain` | D-1 |
| `agent` `approvalNotice` | The core's line is `Ours`; the result is `Theirs`, the words of an interrupted call `Ours` | D-3 |
| `agent` `tell` | Takes a `said.Text` and puts it framed into the context | D-3 |
| `agent` `undelivered`, `finish`, `decided` | Give `tell` the pieces: the error and the failure are `Theirs` | D-3 |
| `agent` `summary` | Escapes the summary by `html.EscapeString` | D-4 |
| `agent` `system.md` | Names the frame for every line of the core | D-5 |
| `.golangci.yaml` | `internal/said` on the list `standard-library` and off the list `unnamed`; allowed to `agent` and `connectors-manager` | D-1 |

## Decisions

- **D-1 The frame is a package of its own.** The application imports ports, `internal/dialog` and
  `internal/approval`; the manager imports ports. Neither may import the other, and the frame is no part of a port
  or of a conversation's values, so it is a package beside them that both import. The code moves as it is; the
  manager's call sites change their names only.

  *Rejected:* the frame in `internal/dialog`: the manager imports no `dialog`, and a notice of the manager is a
  string, not a message.

- **D-2 The application frames without a bound.** `Framed` quotes every piece of theirs whole. The result of a
  call is bounded where it is read (`DUQ_CONNECTORS_RESULT_LIMIT`), and an error's text is as long as its source
  made it; a second cut in the application would need a limit nothing names. `Framed` is `FramedWithin` with the
  largest bound, so the quoting is written once.

- **D-3 What is theirs in a line of the application.** The result of an approved call (`tool.executed`'s content),
  the error of `answer.undelivered`, the failure of `turn.finished` and the error of an `approval.decided` of the
  status `unshown` are `Theirs`: each is stored as a text whose source is a tool, a channel, an engine or a
  provider. The text the core sends the owner in place of an answer was already quoted by `%q` and is `Theirs` too,
  with the same result. The failure of a turn is `Theirs` whole even when the core worded it (`the model did not
  answer in time`): the journal keeps one text and not who wrote it. The words of an interrupted call are the
  core's and stay `Ours`, so a model tells them from a result by the absence of quotes.

  *Rejected:* the outcome of an approved call as a tool response part of the role user: a special form for one of
  the four places.

- **D-4 The summary is escaped where its block is built.** `summary` of `context.go` builds the element, so it
  escapes its content, by `html.EscapeString`, the function `internal/engine/transcript` escapes the history by.
  An apostrophe and a double quote of a summary become `&#39;` and `&#34;`, as they do in the history.

- **D-5 The system text names the frame once.** The sentence about quoted words of a service, which spoke of a
  notice only, speaks of a notice, of every other line in square brackets the core writes and of the line after
  one, and says that a line break in quoted words is written as `\n`.

## Risks

- A result of many lines reads to the model as one quoted line with `\n` and `\"` in it. A model reads Go's quoted
  form; the gain is that no line of a result is a line of the core.
- A journal written before this change is read as it is: the lines are built from the stored texts at each start.
