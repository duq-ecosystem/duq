## Why

Duq does not offer four kinds of a server's tools: one whose name for the model is longer than 64 characters, one
whose name for the model equals an earlier one's after the characters are replaced, one whose name holds a NUL
character, and one whose input schema Duq cannot read. Such a tool is dropped without a word
(`tools-live-in-memory`: "Such a tool is still dropped; it is no longer named"). The owner connects a server that
lists twelve tools, is told of nine, and has no way to learn that three exist or why Duq leaves them: a silent
degraded mode. With a connector's name of up to 24 characters, any tool whose own name is longer than 39 characters
goes this way.

Duq fails fast and tells what it does not do. The rule of what is offered does not change here; what changes is
that nothing vanishes silently.

## What Changes

- The text of a connection (`/connect`, `connectors_connect`, the notice of a finished sign-in) names, after the
  tools it offers, every tool it does not offer, with why: the line
  `Not offered: <tool> (<why>), <tool> (<why>).`
- `/connectors` and `connectors_list` name them under their connector, after the tools Duq offers, each as
  `  <tool>: not offered, <why>`.
- The four reasons, each one sentence, written in the one function that chooses:
  `its name for the model is longer than 64 characters`,
  `its name for the model is the one of an earlier tool`, `its name holds a NUL character`,
  `its input schema is not one Duq reads`.
- The held list of a server holds what Duq chose of it, offered and not, so the choice is still made once a
  reading.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: a tool Duq does not offer is named with why, at a connection and in the list.

## Requirements of open changes this change builds on

- `A tool Duq cannot offer is dropped and not named` and `Duq connects a server by its name or its address`, as
  `tools-live-in-memory` added them: the first is replaced by `A tool Duq cannot offer is named with why`, the second
  has one scenario rewritten. This change is archived after `tools-live-in-memory`.

## Impact

Code: `internal/connectors/manager` (`lists.go`: `choose` in place of `offered`, the held reading with its choice;
`manager.go`: the text of a connection and the lines of the list; `provider.go`: reads the offered tools of the
choice).

Stored: nothing. No table, no column, no secret and no variable is added. The choice is held in memory with the
server's list, which is the server's and is read again after a restart. Dependencies: none.

Deliberately absent:

- **No change of what is offered.** The bound of 64 characters, the replacement of characters, the refusal of a
  second tool of the same name for the model and of an unreadable schema stay as they are. Whether a long name is
  shortened or the bound removed is a decision of the owner that this change does not take.
- No word to the model about a tool that is not offered beyond the two texts above, which it reads as the results
  of `connectors_connect` and `connectors_list`: such a tool is in no search and no description.
- No notice when a server's list changes and a tool stops or starts being offered: the list tells it when it is
  next asked for.
- No state `not offered` among the states of a tool: `connectors_set_tools` neither counts nor sets such a tool,
  and answers `<title> has no tool <name>.` for it, as for any name it does not offer.
- No bound on the number of the tools named as not offered. In the notice of a sign-in the names are the server's
  words and are cut by the bound of that notice, as the names of the offered tools are.
