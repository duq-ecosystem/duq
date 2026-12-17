## Context

`take` in `internal/channel/telegram/telegram.go` hands every private text to `accept` as a `channel.Inbound`;
`accept` in `internal/agent/agent.go` resolves the sender, sends a stranger the stranger's reply, and puts the owner's
message into the inbox. Nothing reads Telegram's entities of an inbound message. The pairing (`Paired`) is a separate
loop of its own that compares the text with `/start <code>` and the code; it is not touched.

The Bot API marks a command in a message with an entity (<https://core.telegram.org/bots/api#messageentity>): the
`type` value "bot_command" (`/start@jobs_bot`), whose `offset` is the "Offset in UTF-16 code units to the start of the
entity" and `length` the "Length of the entity in UTF-16 code units". Telegram's list of global commands
(<https://core.telegram.org/bots/features#global-commands>) states that `/start` "begins the interaction with the user"
and that users "will see a **Start** button the first time they open a chat with your bot"; deep linking
(<https://core.telegram.org/bots/features#deep-linking>) sends `/start <parameter>` when a chat is opened by a link with
a `start` parameter.

Hermes Agent (`hermes_cli/commands.py`) declares `start` in its command registry as "Acknowledge platform start pings
without a reply"; its gateway (`gateway/run_inbound.py`, `_hm_cmd_start`) returns an empty reply for it, and a command
its registry does not know falls through to the agent.

## Goals / Non-Goals

**Goals:** the owner's bare `/start` is confirmed and changes nothing; the meaning of a command is declared by the
channel adapter and read by the agent through the channel port only (`A-3`, `depguard`); the owner check stays first.

**Non-Goals:** a command menu, other commands, commands with arguments, the pairing, the system text.

## Decisions

### D-1. The port names the meaning of a command

`internal/channel/channel.go` declares `type Command int` with `NoCommand` (the zero value: the message is no command
of the registry) and `Start` (the client's start signal). `Inbound` gains `Command Command`. The agent reads the
meaning, never a platform's command name, so it names no adapter.

Rejected: a registry field in `channel.Adapter`. Its only reader would be the Telegram adapter itself, which builds the
`Inbound`; the agent needs the meaning of one message, not the table.

### D-2. The Telegram adapter declares its registry and reads the entity

`internal/channel/telegram/telegram.go` declares the bot's registry as `registry(name string) channel.Command`, a
`switch` on the command's name without its slash: `start` is `channel.Start`, any other name `NoCommand` (a function,
not a package variable, as the linter's `gochecknoglobals` requires). `command(m *telego.Message) channel.Command` returns
the meaning of a message: when one of `m.Entities` has the type `bot_command` (`telego.EntityTypeBotCommand`), offset 0
and a length equal to the text's length in UTF-16 code units (`unicode/utf16`), the name is the text after its slash
with an `@<bot username>` suffix cut off (`strings.Cut`), looked up in `registry`; any other message is `NoCommand`. `take` sets `Inbound.Command` from it. A command followed by text is not the whole text,
so `/start hello` and a deep link's `/start <parameter>` are `NoCommand`.

### D-3. The agent confirms the start signal after the owner check

In `accept`, after the sender is resolved and a stranger has been sent the stranger's reply, a message of the owner
whose `Command` is `channel.Start` returns nil: the channel confirms the update, and nothing enters the inbox, so no
turn, draft, model call, message or journal row follows. Every other message of the owner goes into the inbox as
today. Placing the check after the owner check keeps the stranger's reply for a stranger's `/start` unchanged.

## Risks / Trade-offs

- [A client that sends `/start` without the `bot_command` entity] → the message reaches the model as today; verified
  on production that the Telegram clients send the entity when Start is pressed (task 4.1).
- [`chosen-silence`'s system text still says commands of the messenger reach the model] → true of every command but
  the start signal, which the model never sees; the owner excluded a change of the system text.

## Migration Plan

Deployed with the merged commit by the pipeline; nothing is stored, so nothing is migrated or rolled back.
