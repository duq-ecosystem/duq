## Why

A verification on the production installation found scenarios of the specs that the real model provider cannot be
made to provoke and that no unit test covers, though `test-pyramid` requires every scenario whose subject is logic of
this repository to have a unit test beside the code (`Pipeline: Every scenario of logic has a unit test`):

- `Engine reports an answer without text` (`architecture`) and `An empty answer still fails the turn`
  (`chosen-silence`): nothing shows that an answer without text becomes `the engine returned no text.` and that the
  owner is told `Turn failed: the engine returned no text.`
- `Engine ends a call at the time limit` (`architecture`): nothing shows that the call after a timed-out one is
  answered.
- `Native engine names the model of the configuration` (`engine-native`): nothing shows that the engine is configured
  with the model `models.json` names for the level `default`.
- `Engine takes user messages in a row` (`architecture`): nothing shows that a fresh session of a runtime is given
  every user message of a row.
- `Tool permission is rejected` (`telegram-text-turn`) and `Engine rejects a permission request` (`architecture`):
  nothing shows the owner's outcome, nor that the call after a rejection is answered.
- `A second run of the pairing draws its link anew` (`link-buttons`) and `An interrupted sign-in leaves nothing
  behind` (`signin-terminal`): no test.

## What Changes

Unit tests only, regression tests of behaviour that already works, each beside the code it guards; `design.md` names
them file by file. No working code changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None: no requirement and no scenario changes. The change sets `skip_specs`.

## Impact

Code: test files of `internal/agent`, `internal/engine/process`, `internal/engine/transcript`,
`internal/engine/antigravity`, `internal/engine/native`, `internal/install/screen` and `cmd/duq`.
Stored: nothing. No table, row, secret or file is added.
Deliberately absent: a change of working code; a test that names a specific adapter outside its package; a test of a
vendor's runtime itself (the Claude CLI is started without built-in tools and asks the adapter no permission; what the
CLI does with a request of a built-in tool is verified on production).
