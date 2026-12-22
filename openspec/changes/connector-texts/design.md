## Context

Both texts were read on `origin/master` at the commit this change starts from.

**The card.** `internal/connectors/manager/provider.go:33` declares `setToolsText`, by its comment "the
description of connectors_set_tools, and its card"; `provider.go:88` gives it to the model as the description, and
`setToolsCard` returns it as the card (`provider.go:316`). `internal/approval/approval.go:84` takes the card as the
description of the pending approval, and `internal/channel/telegram/approval.go:52` shows the tool's name in bold,
that description, and the frozen arguments. So the owner reads, under `connectors_set_tools`: `Set how tools of a
connected server run: asks (each call waits for the owner's confirmation), free (runs at once) or off (not given
to the model). The owner confirms it first. Every tool of a connected server asks the owner before each call until
the owner says it may run freely. A key is never taken from the conversation: the owner sends /key <connector>
<key> to Duq.` and then the arguments. This is the author's reading of the plan's line `the card of
connectors_set_tools shows the whole description of the tool`: the tool is `connectors_set_tools` itself. The card
of a server's tool already shows one line of the server's description, cut at 200 characters (`serverCard`).

**The plural.** `internal/connectors/manager/manager.go:364`:
`fmt.Sprintf("%s: %d tools set to %s.", c.Title, len(tools), state)`. The noun is written in the plural for every
number; the command `/connectors <name> <tool> <state>` (`command.go`, `connectorsCommand`) and the tool
`connectors_set_tools` both answer with it.

`origin/connector-outcome` and `connector-faults` were read: neither changes these two lines
(`manager.go:367` and `provider.go:328` of `origin/connector-outcome` are the same statements).

## Structure

No package, port, table, secret, variable or library is added. One package changes,
`internal/connectors/manager`:

| File | What changes | Decision |
|---|---|---|
| `text.go` | A function that returns a number of tools with its noun: `1 tool`, `<n> tools` | D-1 |
| `manager.go` | `SetTools` writes its answer with that function, and so does the text of a connection | D-1 |
| `provider.go` | `setToolsCard` reads the connector, for its title, and returns the line of D-2; the constant `setToolsText` stays the description of the tool and is no longer the card (written in place, it would make `NewProvider` longer than the linter's bound on a function) | D-2 |

Imports: `strconv` of the standard library at most, which the package's rule allows. Ports: unchanged; the signature of `tools.Tool.Card` is unchanged. Stored:
nothing. Configuration: nothing. Libraries: none; by hand, the count with its noun, four lines.

## Decisions

- **D-1 One function counts the tools with their noun.** `text.go`, beside `names` and `states`: it returns
  `1 tool` for one and `<n> tools` for every other number, zero included. `SetTools` answers
  `<title>: <count> set to <state>.` with it. The text of a connection, `<title> is connected as <name> with <n>
  tools: …` (`Manager.connected`), counts the tools it kept by the same function.
- **D-2 The card is a line about the call, not the tool's description.** `setToolsCard` checks the arguments as
  it does, then reads the connector by `Manager.known`, the function `SetTools` reads it by, and refuses with
  `No MCP server is connected as <name>.` when it is not kept, as the card refuses today through the error of the
  tools' store; then it names the tools by `Manager.named`, freezes the arguments with those names, as today, and
  returns `Set <count> of <title> to <state>`, the count by the function of D-1 over the names it froze. The state
  is the one of the arguments, which the schema has checked. A tool the connector does not have is still told by
  the call after the approval, as today.

  *Rejected:* the names of the tools in the line: the arguments under it name them. *Rejected:* a cut of the
  description, as for a server's tool: the text is Duq's own and is written for the model; no part of it tells
  the owner what this call sets.

## Estimate of working lines

Lines of working Go without comments and blanks; the count before and after goes into the pull request.

| Decision | Added | Removed |
|---|---|---|
| D-1 the function and the answer of `SetTools` | 6 | 1 |
| D-2 `setToolsCard`, the constant written in place | 5 | 4 |
| Total | 11 | 5 |

Tests: the expected text changes in five cases (`manager_test.go`, `command_test.go`, `provider_test.go`); one
case of the count is added, about 10 lines, and the case of the card asserts the line in place of the
description's beginning.

## Risks

- A connector whose title is long makes a long line: the card's line is as long as the title the registry or
  the server gave, as the card of a connection already is.
- `connector-outcome` adds functions at the end of `text.go`: the rebase of the branch merged second joins two
  additions.
