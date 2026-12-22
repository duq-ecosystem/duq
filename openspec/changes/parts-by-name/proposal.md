## Why

`agent.New` turns two lists, the channels and the commands, into two maps by name, and writes what it refuses case
by case.

- Two commands of one name are refused with `agent: two commands named "<name>"`. Two channels of one name are not:
  the map takes the last, and the first receives nothing, without an error. A composition root that builds one
  channel twice gets an agent that listens to one of them.
- `the default channel <name> does not support approvals` is the one refusal of `New` that does not begin with
  `agent: `, so the one line a program ends with does not say what refused.

`AGENTS.md`: raise on an unexpected condition; fail fast.

## What Changes

- "A list of parts by name, two of one name refused" is one function of `internal/agent`, `byName`, which `New`
  calls for the channels and for the commands. Two channels of one name fail `New` with
  `agent: two channels named "<name>"`. The loop that filled the channels and the loop that checked the commands go.
- The refusal of a default channel without approvals is `agent: the default channel <name> does not support
  approvals`: every error of `New` begins with `agent: `.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the application is not built from two channels of one name.
- `telegram-text-turn`: the errors of `agent.New`, each beginning with `agent: `.
- `owner-approval`: the text of the refusal of a default channel without approvals.

## Requirements of open changes this change builds on

None: no open change modifies `The application is built only from all its parts`, `The application is built by
agent.New` or `A gated call is shown as a card in the default channel`.

## Impact

Code: `internal/agent/agent.go` (`New`, `byName`).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No change of what a name of a channel or of a command may be, and no check of an empty name.
- No change of the order of the refusals of `New`: the channels, the default channel, its approvals, the commands.
- No change of the errors of `Start`, which are told to the owner of an installation and name no package.
- `A card answered after a restart of the core still runs` of `owner-approval` is copied with its requirement
  unchanged, as OpenSpec modifies a requirement whole; this change gives nothing to verify of it on the production
  installation.
