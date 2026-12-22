## Why

An answer whose send did not arrive is a failure nobody is told of: `turns.deliverAnswer` writes a warning to the
log, appends nothing to the journal, leaves the turn open, and the core sends the same answer again at the next
input or the next start. The model never learns of it. The owner named both halves a defect: Duq must see the
error and its cause, and nothing is sent again.

A message refused for good already closes its turn with `answer.undelivered` and is told to the model. The two
outcomes become one path.

## What Changes

- **A failed send is an event that closes its turn.** Whether the message did not arrive or was refused for good,
  `send.failed` is appended at once with the error's text, and `refused` for a refusal.
- **The model reads it at its next call**, whatever input starts that call: a notice after the turn's messages
  states how many messages of the answer arrived, the kind of the failure and its cause. It states the fact and
  gives no instruction.
- **Nothing is sent again**: not by the core at the next input, not at a start, and no model call is made for the
  failure. The requirement `An answer that did not arrive is sent again before the next turn` is removed.
- **A start.** A turn whose send failed is closed, so a start does nothing for it. Unchanged: a turn that was
  running is run again, and a finished turn whose send was never tried or was cut short by the stop is sent after
  the start, a long one from the message after its last `answer.part`. That is its first send, not a repeat.
- `answer.undelivered` is appended no more; a journal that holds it is read, each as a `send.failed` of a
  message refused for good, which is what it recorded.

The same path covers every text a turn sends, `Turn failed: …` included.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: what a failed send leaves in the journal and in the model's context, and that nothing is
  sent again.

## Open changes this change builds on

`send-outcome` and `foreign-text-framed` are merged and not archived; the text of the requirements below is taken
from their deltas, the later one where both modify a requirement. Both are archived before this change, in that
order.

| Capability | Requirement | Text taken from | Here |
|---|---|---|---|
| `telegram-text-turn` | `An answer that did not arrive is sent again before the next turn` | `send-outcome` (added there) | removed |
| `telegram-text-turn` | `An answer that cannot be sent is told to the model` | `foreign-text-framed` (modified there after `send-outcome`) | modified |
| `telegram-text-turn` | `A long answer is continued from the message that was not sent` | `foreign-text-framed` (modified there after `send-outcome`) | modified |

No other open change on `master` modifies them. `commands-are-inputs`, open as a pull request, changes
`turns.advance` and the fold of `events.go` too: the one of the two merged second is rebased over the other. The
port `Channel` is not changed.

## What is stored

One new type of event in the table `events`; no table, no column, no secret.

| Event | `data` | Why it exists |
|---|---|---|
| `send.failed` | `{"error":"<text>"}`; with `"refused":true` for a message refused for good | The journal is the single source of truth of the conversation (`A-6`): that a message of an answer failed, how and why is a fact of the turn, and the notice the model reads is folded from it. |

The number of the failed message is not stored: it is the count of the turn's `answer.part`. The error's text holds
no secret (`No error holds the bot token`). A core of an earlier version does not start on a journal that holds
`send.failed`, as with every new type of event.

## What is deliberately absent

- No send after a failure, by anyone or anything; no model call for it; no report of a channel that it can send
  again; no timer, count or pause. The owner does not get that answer unless the model, having read the notice at
  a later call, chooses to say it.
- **An approval card that cannot be sent**: closed as `unshown` with its cause in the journal and told to the
  model at its next call, as `owner-approval` states. It already follows this rule.
- **Buttons of a decided card that cannot be removed**, **a reply of the core** (the stranger's, the fixed one, a
  command's), **a draft**, **the acknowledgement of a press**: a line of the log, as today. None is the model's
  action and none has a turn.
- No scenario on the production installation of a failed send: nothing there makes the real Telegram fail, and a
  program that imitates it is forbidden (`A-14`).

## Impact

Code: `internal/agent` only: `events.go` (`send.failed`, its data, its handler and notice; `undeliveredData` and
the handler `undelivered` go), `turns.go` (`deliverAnswer`, `deliver`, `advance`). No dependency, no variable.
