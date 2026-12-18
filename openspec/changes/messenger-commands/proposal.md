## Why

The project owner wants Duq to know about every command he sends in the messenger, a bare `/start` included, and to
decide by itself whether to answer: a command belongs in the context, an answer to it is not required. Today the
Telegram adapter drops the owner's bare `/start` (`start-signal`), and every other command reaches the model as plain
text, so the model cannot tell a command the client sent from words that happen to begin with `/`.

## What Changes

- An inbound message carries the name of the messenger command it begins with, as its platform marks it, or none.
  The Telegram adapter takes it from a `bot_command` entity at offset 0, without the slash and without `@<bot
  username>`: `/start`, `/start@<bot>` and `/start hello` all carry `start`; a text that begins with `/` without that
  entity carries none.
- The channel's registry of commands and the start signal are removed: the owner's bare `/start` is an input like
  any other and reaches the model.
- The journal's `input.received` keeps the command's name beside the message, whose text stays as sent.
- The model sees a message with a command preceded by the line `[command /<name>]`; the system text of Duq tells the
  model that such a message was sent as a command of the messenger and that it chooses whether to answer it, as it
  does for every input (`NO_REPLY`).
- Unchanged: the owner check comes first, so a stranger's `/start` gets the stranger's reply and nothing is kept;
  pairing by `/start <code>` during installation is untouched.
- The version is raised to `0.0.0.5`: the owner sees new behaviour.

## What is stored

One optional field `command` in the data of `input.received`: the name of the command, absent for a message without
one. No table, column, event type or migration is added; older rows read as messages without a command.

## What is deliberately absent

- No command menu: `setMyCommands` is not called.
- No meaning of any command in the code: the core does not branch on a command's name; the model decides.
- No recognition of a command by its text: only the platform's mark makes a command.
- No change to where the rule of silence lives: it stays in `internal/agent/system.md` until the capability `persona`
  replaces that file.
