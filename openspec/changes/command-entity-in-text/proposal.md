## Why

Telegram marks a command by a `bot_command` entity, whose offset and length are measured in the UTF-16 code units of
the message's text (<https://core.telegram.org/bots/api#messageentity>). `command`
(`internal/channel/telegram/receive.go`) reads the command's name off the text by that length. For an entity at
offset 0 whose length is below one or beyond the text it answers "no command", and the message goes on as plain
text: a `/engine` or a `/key` of the owner would reach the model as words, and nothing would say why.

Telegram sends no such entity, so the condition is one the code does not expect, and `AGENTS.md` says what to do
with it: "Raise on an unexpected condition. Fail fast", and never "a fallback path, a silent default". The silent
answer was written in place of a panic of the slice; the origin is that `command` had no way to say "this message
is not what Telegram promises", since it returned no error.

Nothing the owner observes changes: no requirement is added, changed or removed.

## What Changes

- `command` returns an error for a `bot_command` entity at offset 0 that does not lie inside the text; the error
  names the message by its chat and its number.
- `Receive` ends with that error before the message is handed over, so the update is not confirmed; `Paired` ends
  with it too.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement changes.

## Impact

Code: `internal/channel/telegram/receive.go` (`command`, `take`), `pairing.go` (`Paired`).

Stored: nothing. Dependencies: none added, none removed.

Deliberately absent: a check of any other entity, and of a `bot_command` entity that is not at offset 0: the adapter
reads neither.
