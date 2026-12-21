## Why

The project owner asked that the deployment have no tests: it is a simple process, and every green push to `master`
runs it for real. Three tests of `duq deploy` exist all the same, one of them on the real Docker.

## What Changes

- The three tests of `duq deploy` are removed: `TestDeploymentRefusesAnArgumentThatIsNotAHash` and
  `TestDeploymentTakesTheInstallDirectoryFromTheProgramItWasGiven` of `cmd/duq`, and `test/compose/deploy_test.go`.
- `AGENTS.md` forbids a test of `duq deploy`.
- No code of the programs changes.

Stored: nothing.

Deliberately absent:

- The scenarios of `duq deploy` in `foundation` stay as they are: their titles do not start with `Pipeline:`, so they
  are verified on the production installation.
- The tests of the installer and of the stack in `test/compose` stay: they are not tests of the deployment.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-pyramid`: gains the requirement that the deployment has no test.

## Impact

`cmd/duq/main_test.go`, `test/compose/deploy_test.go`, `AGENTS.md`.
