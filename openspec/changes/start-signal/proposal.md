## Why

A Telegram client sends `/start` when its user presses Start or opens the bot's chat again. Today the owner's bare
`/start` reaches the model as an ordinary message, so what the owner sees depends on the engine: one model greets,
another answers `NO_REPLY`. The project owner decided, by the practice of Hermes Agent (a command registry in which
`start` is a platform start ping acknowledged without a reply, and an unrecognised command falls through to the
agent), that the start signal of the client gets no answer and starts no turn.

## What Changes

- The channel port names what a command of a channel's registry means to Duq; it knows one meaning, the client's
  start signal. An inbound message carries the meaning of the command it is, or none.
- The Telegram adapter declares its registry: the command `start` is the start signal. A message is that command only
  when Telegram marks it so, by a `bot_command` entity at offset 0 that spans the whole text (`/start` or
  `/start@<bot username>`).
- The owner's bare `/start` is confirmed to Telegram and nothing else happens: no model call, no draft, no message, no
  row in the journal.
- Unchanged: a command the registry does not declare, and `/start` followed by any text, reach the model as an
  ordinary message, as today; the owner check runs first, so a stranger who sends `/start` gets the stranger's reply
  as today; pairing by `/start <code>` during installation is untouched.
- The requirement `Every input reaches the model, which may choose silence` of the change `chosen-silence`, not yet
  archived, said that `/start` reaches the model; its text and its scenario now name a command the registry does not
  declare.
- The version is not raised: this fixes a defect of the current version.

## What is stored

Nothing. The bare `/start` of the owner is not put into the inbox and leaves no row in the table `events`. The
journal records turns (`architecture`, `The journal records every turn`), and an input becomes a turn only by entering
the inbox (`architecture`, `Everything that starts a turn enters through the inbox`); no spec requires an inbound
message that starts no turn to be journaled. No table, column, event type, bus message or migration is added.

## What is deliberately absent

- No journal row of the start signal: no `input.received`, no new event type (see What is stored).
- No command menu: `setMyCommands` is not called.
- No other command: `/help`, `/new` or any other is not declared and reaches the model as today.
- No meaning of `/start` with text after it, deep link parameters included: it reaches the model as today.
- No recognition of a command by the text alone: a message that starts with `/` without Telegram's `bot_command`
  entity at offset 0 is an ordinary message.
- No change of the system text, of the silence marker `NO_REPLY`, of the stranger's reply, or of the pairing.
- No log line, counter or setting of the start signal.

## Capabilities

### New Capabilities

- `start-signal`: the channel's registry of commands; the client's start signal, which the owner sends with a bare
  `/start`, gets no answer and starts no turn; any other command reaches the model.

### Modified Capabilities

- `telegram-text-turn`: `Owner text gets an answer` runs a turn for every text message of the owner except the start
  signal.

## Impact

- `internal/channel/channel.go`: the type of a command's meaning, its one value `Start`, and the field of `Inbound`
  that carries it.
- `internal/channel/telegram/telegram.go`: the registry of the bot's commands and the reading of a `bot_command`
  entity; its tests.
- `internal/agent/agent.go`: `accept` confirms the owner's start signal and does nothing else; its tests.
- `openspec/changes/chosen-silence/specs/chosen-silence/spec.md`, `openspec/changes/chosen-silence/proposal.md`: the
  bare command that reaches the model is one the registry does not declare.
- `AGENTS.md`: the rows of `internal/channel`, `internal/channel/telegram` and `internal/agent` name the command
  registry and the start signal.
- `docs/capabilities.md`: the row of `start-signal`.
