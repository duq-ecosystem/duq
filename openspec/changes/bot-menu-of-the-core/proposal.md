## Why

The menu of the bot in Telegram shows commands that are not Duq's: `/approve` and `/pair`, set for the same bot by
an older program. Duq answers neither. The origin is that Duq never tells its platform which commands it has:
nothing in the repository calls the Bot API's `setMyCommands`, so the list Telegram keeps for the bot is whatever
was last written there by anyone. The commands Duq does answer (`/connect`, `/connectors`, `/key`, `/engine`) are
in no menu.

The commands of the core already have one source: the values of `command.Command` the composition root gives the
agent (`agent.Parts.Commands`). They have a name and no line that says what they do, which a menu needs.

## What Changes

- At its start the core makes its own commands, each with a line that says what it does, the whole menu of
  commands of every channel that has one. In Telegram the bot's menu shows `/connect`, `/connectors`, `/key` and
  `/engine`, and no command Duq does not answer.
- A command of the core says what it does: `command.Command` gains `Description`.
- The channel port gains the optional port `Menu`, kept by the contract suite and by the channel in memory.
- A menu the platform does not take stops the start of the core, with an error that names the channel.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `channels-one-path`: the commands of the core are the menu of every channel that has one.
- `channel-choice`: the port `Menu` and its case of the contract are added; the platform's side tells the commands
  offered, and the channel in memory offers the port.
- `engine-command`: a command of the core has a description.

## Requirements of open changes this change builds on

`commands-apart` and `commands-are-inputs`, unarchived on `master`, state the port `command.Command` in
`engine-command` (`The port command.Command answers through a reply that cannot fail`). This change does not modify
that requirement: the description is a requirement of its own, added beside it.

## Impact

Code: `internal/command` (`Command.Description`), `internal/command/commandtest`, `internal/command/enginecommand`
and `internal/connectors/manager/command.go` (the line of each command), `internal/channel` (`Command`, `Menu`),
`internal/channel/channeltest` (the view `Menu`, `SetMenu`, `Offered`, the case of the contract),
`internal/channel/telegram/menu.go` (`SetMenu`), `internal/agent/agent.go` (`showMenu`, called by `Start`).

Stored: nothing. The menu is the platform's; the core writes it again at every start from the commands it is built
with.

Dependencies: none added. `github.com/mymmrac/telego`, already the client of the Bot API, has `SetMyCommands` and
`DeleteMyCommands`.

Deliberately absent:

- No read of the platform's menu before the write and no comparison with it: the write is the whole list.
- No menu per chat, per kind of chat or per language: one list, in the Bot API's default scope.
- No retry of a menu the platform did not take, and no start without it.
- No check of a command's name or description by Duq: the platform refuses what it does not take, and the start
  stops with its words.
- No command of the messenger that Duq does not answer by itself (`/start`) in the menu.
