## Context

`cmd/duq` builds the commands of the core (`server.build`: the three of `manager.Commands` and the engine command)
and gives them to `agent.New` as `Parts.Commands`, with the channels as `Parts.Channels`. The agent is the one place
that holds both. A channel is asked for what only some platforms have through an optional port of
`internal/channel` (`Drafts`, `Approvals`, `Choices`), which the contract suite of `channeltest` covers for the
channels that offer it.

The Bot API (https://core.telegram.org/bots/api#setmycommands, read for this change):

- `setMyCommands` takes `commands`, at most 100 `BotCommand`, and optionally `scope` (default
  `BotCommandScopeDefault`) and `language_code` (empty: every user of the scope whose language has no list of its
  own). It replaces the list of that scope and language.
- `BotCommand`: `command`, 1 to 32 characters, lowercase English letters, digits and underscores; `description`, 1
  to 256 characters.
- `deleteMyCommands` deletes the list of a scope and language.
- "Determining list of commands": the menu of a private chat shows the first list that is set of the scopes
  `chat`, `all_private_chats`, `default`, each first with the user's language and then without.

## Structure

No package, table, variable, process or library is added.

| Name | What changes | Decision |
|---|---|---|
| `command.Command` | Gains `Description() string`: one line that says what the command does | D-1 |
| `enginecommand.Command`, `manager.textCommand`, `commandtest.Command` | Each returns its line | D-1 |
| `channel.Command` | New value: `Name`, without the slash, and `Description` | D-2 |
| `channel.Menu` | New optional port: `SetMenu(ctx, []Command) error` | D-2 |
| `channeltest.Channel` | The view `Menu` (the channel with approvals and the menu), `SetMenu`, which records `menu <commands>`, and `Offered` | D-2 |
| `channeltest.Platform` | Gains `Offered`, the commands the platform offers; `Contract` gains the case of `Menu` | D-2 |
| `telegram.Channel.SetMenu` | `setMyCommands` without scope and language; `deleteMyCommands` for no command | D-4 |
| `agent.Agent.showMenu` | Called by `Start`: the commands of `Parts.Commands`, in their order, to every channel of `Parts.Channels` that is a `channel.Menu` | D-3 |

`internal/agent` imports nothing new: it has `internal/channel` and `internal/command` already.
`internal/channel/telegram` imports nothing new.

## Decisions

- **D-1 A command says what it does itself.** The line is a method of the port beside `Name`, so the one list of
  the commands, `Parts.Commands`, is the one source of the menu, and a command added to the composition root is in
  the menu without another edit. The port has three methods (`A-4`). The lines: `connect`, `Find an MCP server and
  connect it`; `connectors`, `List the connected servers, remove one, set its tools`; `key`, `Give a server the key
  it waits for`; `engine`, `Show the engine I run on, or switch it`.

  *Rejected:* a table of descriptions by name in the composition root or in the agent: a second place that names
  every command, which a new command would have to be added to.

- **D-2 The menu is an optional port of the channel.** `Menu.SetMenu` takes the whole list and promises that it is
  all the platform offers afterwards: what was offered before is replaced, and no command leaves none. The value
  `channel.Command` is the port's own, as `channel.Choice` is: `internal/channel` imports the standard library
  only. The contract suite sets two commands, then one, then none, and asks the platform's side what it offers
  after each; no message is posted by it.

  *Rejected:* a parameter of `adapter.Adapter.New`: the commands would reach the channel from the composition root
  past the application, and the adapter would call its platform while it is built, which `New` promises not to.

- **D-3 The application shows the menu at its start, and a failure stops the start.** `Start` already refuses a
  core that cannot run what the journal holds; the composition root has by then asked the platform whether it takes
  the credential (`Check`), so a failure here is the platform refusing the list or not answering. The error is
  `the menu of the channel <name>: <the platform's error>`. Compose starts the core again (`restart:
  unless-stopped`), which is the one repetition there is. The menu is written at every start, whatever the platform
  holds: the write is idempotent, and the core keeps no record of it.

  *Rejected:* logging the failure and starting without the menu: a degraded mode, and the menu would silently stay
  somebody else's. *Rejected:* writing the menu only when it differs: a read of the platform and a comparison for
  nothing the owner observes.

- **D-4 Telegram: the default scope, every language.** `SetMenu` calls `setMyCommands` with the commands alone,
  and `deleteMyCommands` without parameters for an empty list, as `setMyCommands` is documented for a list of
  commands. The default scope is where a program that names no scope writes, and what the menu of every chat falls
  back to.

  *Rejected:* writing the scope `all_private_chats` or the owner's chat as well: Duq would own lists it has no
  requirement for, and a list of a narrower scope left by another program is not known to exist.

## Risks

- A list another program left for the bot in a narrower scope (`all_private_chats`, the owner's chat) or for a
  language stays shown in place of Duq's: this change writes the default scope only. The production scenario shows
  whether the bot of the installation has one.
- A name Telegram does not take as a command (an uppercase letter, a hyphen, more than 32 characters) stops the
  start. The four names of the core are lowercase words.
