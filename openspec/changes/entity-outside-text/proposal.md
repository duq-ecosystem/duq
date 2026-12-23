# Proposal: entity-outside-text

## Why

In `internal/channel/telegram/receive.go`, `command` currently returns an error when a `bot_command` entity at
offset 0 does not lie inside the message text. That error ends `Receive`, `Run`, and the core without confirming the
update, so on the next start Telegram delivers the same update again and the core stops again in a loop.

## What Changes

- `command` becomes a method on `*Channel` returning `(name string, words []string)` with no error.
- An entity marks a command only when it is a `bot_command` at offset 0 whose length lies inside the text (`1 <= length
  <= len(units)`). Any other `bot_command` at offset 0 logs `telegram entity outside its text` with `chat` and `message`,
  and the message reaches the model as plain text.
- `take` then has `accept` as its only source of errors.

## What Is Stored

Nothing new is stored.

## What Is Deliberately Absent

- No skipping of the update: the owner's message would be lost without a word.
- No catching errors of `take` in general: a failure of `accept` (the journal) must still stop reception without
  advancing the offset.
