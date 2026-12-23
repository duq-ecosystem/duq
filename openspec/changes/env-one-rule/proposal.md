## Why

What a line of `.env` is — `KEY=value`, or a comment, or empty — is written four times: in the installer
(`variable` of `internal/install/config.go`) and in the helpers of three test packages, each with its own
`strings.Cut(line, "=")` and its own test for `#`: `internal/install/stack_test.go` (`writeEnv`, `parse`),
`test/compose/install_test.go` (`exampleEnv`, `exampleEnvWith`) and `test/integration/core_test.go` (`coreEnv`). The
tests read and write the files the installer reads and writes by rules of their own, so a change of the rule leaves
them reading another format than the code under test.

The rule could not be shared where it was: it is private to `internal/install`, and `test/integration` tests the
core, not the installer.

## What Changes

A refactoring: no program reads or writes another text, and nothing the owner observes changes.

- The rule lives beside the text it reads, in the package `deploy`: `Variables` returns the variables of the text
  of a `.env`, and `Env` the text of `.env` in the lines of `.env.example`, each variable with its value.
- The installer and the three test packages call them. `variable`, `parseEnv` and `envText` of `internal/install`,
  `parse` and the body of `writeEnv` of its tests, `exampleEnv` of `test/compose` and the loop of `coreEnv` go.
- The requirement of the package `deploy` says what it holds now, and names the tests as its importers:
  `test/integration` already was one.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `install`: what the package `deploy` holds and who imports it.

## Requirements of open changes this change builds on

| Capability | Requirement | Latest text in |
|---|---|---|
| `install` | `The package deploy and the install script` | `install-script-whole` (MODIFIED) |

## What is stored

Nothing. No table, no column, no secret, no variable.

## What is deliberately absent

- A library for `.env`: the files are the installer's own, written in the lines of `.env.example` and read by
  Docker Compose; the rule is one `strings.Cut`.
- A test of the two functions alone: they are the installer's code moved, shown by the tests of `internal/install`
  that read the `.env` an installation and a switch write.

## Impact

Code: `deploy/env.go` (new), `internal/install` (`config.go`, `install.go`, `switch.go`). Tests:
`internal/install/stack_test.go`, `test/compose/install_test.go`, `test/compose/stack_test.go`,
`test/integration/core_test.go`. Documents: `AGENTS.md` (the row of `deploy`). Configuration: none. Dependencies:
none. Migrations: none.
