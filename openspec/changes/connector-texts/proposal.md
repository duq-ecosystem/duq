## Why

Two texts of the connectors were seen wrong on the production installation, and no change holds them.

- The approval card of `connectors_set_tools` shows the whole description of that tool: how the three states run,
  that every tool of a server asks first, and how a key is given. That text is written for the model. The card
  does not say in words which server is set, to which state, or how many tools.
- Setting one tool is answered `<title>: 1 tools set to <state>.`, and a connection of one tool
  `<title> is connected as <name> with 1 tools: …`, and the description of `tool_search` that counts a server's
  tools `<server>: 1 tools`.

## What Changes

- The card of `connectors_set_tools` is one line of Duq's, `Set <n> tools of <title> to <state>`; the arguments
  under it name the tools, as today.
- The answer of a setting, to the model and to the command `/connectors`, counts with its noun: `1 tool`, and
  `<n> tools` for every other number. The card and the text of a connection count the same way, by the same
  function.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: the answer of `connectors_set_tools` and of `/connectors <name> [<tool>] <state>` for
  one tool.
- `connector-hardening`: what the card of `connectors_set_tools` shows.
- `tool-discovery`: the text of a connection of one tool.

## Requirements of open changes this change builds on

`connector-faults`, `core-survives` and `runtime-contract`, in flight on `master`, and `connector-outcome`, on its
branch, modify neither `The owner tells Duq how each tool runs` of `external-connectors` nor
`A card shows what will happen, in Duq's words` of `connector-hardening`. The first is modified here from its text
in `openspec/specs`; the second is left as it is, and the card's text is a requirement added beside it, so that
its sentence `The card of connectors_set_tools SHALL name the tools` and its scenario
`Pipeline: All tools are named on the card` stay true: the frozen arguments name them.

## Impact

Code: `internal/connectors/manager` only: `text.go` (the count with its noun), `manager.go` (`SetTools`, the text
of a connection),
`provider.go` (`setToolsCard`, and the constant that was both the description and the card). Tests of the same
package: the expected texts of five cases, and the case of the card. `connector-outcome` adds functions to
`text.go` and lines to `manager.go`: the branch merged second is rebased, and no line of the two overlaps.

Stored: nothing. The frozen arguments of an approval keep their form.

Dependencies: none added, none removed.

Deliberately absent:

- No library of plurals: Duq's texts are English, and the one noun is counted by one function of four lines;
  `golang.org/x/text/feature/plural` needs a catalogue of messages and a printer for it.
- No names of the tools in the card's line: the arguments under it name them, and a server of a hundred tools
  would name them twice.
- No meaning of the state on the card, and no change of the description the model is given.
- No change of the card of a server's tool, of `connectors_connect` or of `connectors_remove`, and none in
  `internal/approval` or `internal/channel/telegram`: they show what the tool's card gives.
