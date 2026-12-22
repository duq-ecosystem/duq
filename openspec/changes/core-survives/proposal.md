## Why

An audit of `master` found that one failed send stops the core, and the restart repeats it: a stranger who blocked
the bot, a card the owner deleted, an answer Telegram refuses. Each ends `Receive` or the runner, `Run` returns,
the container restarts, the same update or the same turn is taken again, and the owner's messages wait behind it.
The same audit found an approved call with consequences that runs twice when the core stops before its outcome is
recorded, an empty message sent for a reply of tool calls alone, and a long answer sent again from its first
message. The owner decided: the core does not fall from the failure of handling one message, one turn or one send;
a failure that reaches the model is shown to the model with its reason, and the model decides; the core stops only
for a wrong configuration at start and for the loss of the database.

## What Changes

- A reply of the core itself that cannot be sent (to a stranger, the fixed "only text" reply, a command's reply) is
  logged as an error; its message counts as handled.
- An answer that cannot be sent closes its turn with a new event, and the next model call is told so with the
  reason. **BREAKING** for the requirement that an unsent answer stops the core.
- A long answer is recorded message by message; after a stop it continues from the message that was not sent.
- An approved call is preceded by a new event; a call started and not finished when the core starts is not run
  again: the model is told it was cut off. An approved call whose provider fails is told to the model as an error
  outcome instead of failing the turn. **BREAKING** for `An approved call that cannot run fails its turn`.
- A card whose buttons cannot be removed is still closed; a card that cannot be shown closes its approval, and the
  model is told why. A press whose acknowledgement fails is still confirmed.
- A reply of tool calls and no text sends the owner nothing; only the card is shown.
- `events.data` becomes `json`, so an answer or a tool's result that holds the escape `\u0000` is appended.
- Every call of the Bot API but the long poll is bounded by the new variable `DUQ_TELEGRAM_CALL_TIMEOUT`.
- A failure of the journal during a compaction stops the core instead of being written as the turn's failure.
- The Telegram adapter: an input is named by the message's or the press's own identifier, not by the update's,
  which Telegram may repeat; a draft is never longer than the limit; a single `$` is no mark of a draft.
- Code that nothing needs is removed (`design.md`, "Removals"), and the requirement that pinned the table of input
  kinds with it. The working code of the touched packages gets smaller.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `telegram-text-turn`: no send stops the core; the undelivered answer; a long answer by messages; the origin of an
  input; the acknowledgement of a press; `events.data` as `json`.
- `owner-approval`: `tool.started`, the interrupted call, the failed call told to the model, the card that cannot be
  closed or shown.
- `engine-isolation`: a reply of tool calls without text sends nothing.
- `chosen-silence`: an empty answer is a failure only without tool calls.
- `context-compaction`: an error of the journal under a compaction stops the core.
- `live-answer`: the draft's limit counted whole; a single `$`; the drafter stated by what is observed.
- `channel-choice`: `Send` by message; the identifier of an `Inbound`; the contract of an approval's identifier.
- `formatted-answers`: the time bound of a Bot API call and its variable.
- `start-signal`: the scenario of a stranger's `/start` is a pipeline scenario, shown by a unit test; its requirement
  keeps its text under a new name.
- `architecture`: the journal's `Event` without a time; `events.data` as `json`; the table of input kinds no longer
  required.

## Impact

Stored, each in the table `events`, no new table:

- `tool.started` `{"id":"<approval>"}`: appended before an approved call runs. Reason: without it a call whose
  outcome was never recorded cannot be told from a call that never started, and is run twice.
- `answer.part` `{}`: appended after each sent message of an answer that has a later one. Reason: the journal is
  the only state that outlives a stop; the count of these rows is the message to continue from.
- `answer.undelivered` `{"error":"<reason>"}`: closes a turn whose answer could not be sent. Reason: the turn must
  end, and the model must be told with the reason.
- `approval.decided` gains the status `unshown` with `error`. Reason: an approval whose card cannot be shown must
  end, and the model must be told with the reason.
- The column `events.data` changes from `jsonb` to `json` by the migration `0003_events_json.sql`; the rows are kept.

Configuration: `DUQ_TELEGRAM_CALL_TIMEOUT` in `deploy/.env.example`, passed to the core by `deploy/compose.yaml`.
Dependencies: none added, none removed. Code: `internal/agent`, `internal/channel` and its double,
`internal/channel/telegram`, `internal/journal` with its double and its adapter of Postgres,
`internal/identity/postgres`, `internal/migrations`, `deploy/.env.example`, `deploy/compose.yaml`, `AGENTS.md`.

Built on requirements of open changes, which are archived first:

| Capability | Requirement | Its latest text is in |
|---|---|---|
| `telegram-text-turn` | Turns of a chat run one at a time, in order (removed here, replaced); What telegram-text-turn stores | `structure-agent` |
| `owner-approval` | Approve runs the frozen call once; An approved call that cannot run fails its turn; What owner-approval stores | `structure-agent` |
| `live-answer` | The drafter shows the latest report, one call at a time | `structure-agent` |
| `channel-choice` | The port Channel; The value Inbound; The port Approvals | `structure-channel` |
| `formatted-answers` | The port Channel carries Markdown to Telegram; The configuration of the Telegram adapter | `structure-channel` |
| `architecture` | The port journal; What architecture stores | `structure-core` |

Every other modified requirement is written from `openspec/specs/`.

Deliberately absent: no retry of a failed send, by a timer, a count or the next input; no queue of unsent answers;
no event that closes an interrupted call (the absence of `tool.executed` after `tool.started` is the fact); no
continuation of a card sent in part; no classification of Telegram's errors by their text; no time bound of the long
poll other than the one it has; no change of the column `created_at`, which stays for a person who reads the table.
