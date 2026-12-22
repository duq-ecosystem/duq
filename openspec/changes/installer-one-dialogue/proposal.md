## Why

The review of second mechanisms of 2026-12-22 names, in the installer, what is held or declared twice beside a main
one. Two of its findings need no decision of the owner and hold against the code:

- **"Is a terminal" is held three times.** `cmd/duq` measures the terminal once (`screen.Measure`, which returns
  `screen.Display.Terminal`) and then copies the answer into `install.Options.Terminal` and into
  `compose.Stack.Terminal`. The installer is told the fact twice, as its option and inside its stack, and nothing
  but the composition root keeps the two equal.
- **`Screen` is two interfaces never used apart.** `install.Screen` embeds `Dialogue` and `Steps`; no function, field
  or test names either of the two.

## What Changes

A refactoring: what the owner observes does not change, and no requirement is added.

- The installer is told once whether it runs on a terminal, by `install.Options.Terminal`, and tells each dialogue
  of the stack: `Stack.Dialogue` takes it. `compose.Stack.Terminal` is deleted.
- `install.Screen` is one interface of five methods; `install.Dialogue` and `install.Steps` are deleted.

Two more findings of the review were checked against the code and are left, each for the reason given:

- **Two mechanisms of "ask until accepted".** They are two things the owner sees, each fixed by a requirement in
  force: a refused channel credential is shown under the field, which stays (`install`, `The styled token question is
  a field`), and a refused sign-in is shown as `✗ <refusal>` above a new field after the check's spinner
  (`signin-retry`, `engine-claude`). One mechanism for both changes one of the two drawings: a decision of the owner.
  `plainSignIn` and `styledSignIn` stay with the two questions; the plain `until` is already the one loop of the
  plain screen's three questions.
- **`internal/provision` only forwards.** Of its five functions one forwards (`NodeKey`); `Credential` reads the one
  "not found", `CredentialAccepted` and `KeepCredential` each hold a rule, and `SignIn` is the loop of attempts of
  `signin-retry`, with its own tests and used by the tests of `internal/engine/native`. The requirement
  `The installer is an application with ports` (`architecture`) says that `cmd/duq` holds no use case of the
  installation and names the package for them: moving them is a decision against a requirement in force.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `install`: what the port `Screen` declares.

## Requirements of open changes this change builds on

| Capability | Requirement | Latest text in |
|---|---|---|
| `install` | `The port Screen of the installer asks and steps` | `sign-in-return` (ADDED) |

## What is stored

Nothing. No table, no column, no secret, no variable.

## What is deliberately absent

- A change of what a screen draws, of a question, of a status flag or of the special case without a terminal.
- A method `Terminal` of `Screen` in place of `install.Options.Terminal`: it would be the sixth method of the
  interface, past the linter's bound of five. What `screen.Measure` returns stays the origin of the fact, and
  `cmd/duq` gives it to the screen's constructor and to the installer's option.

## Impact

Code: `internal/install` (`ports.go`, `install.go`), `internal/install/compose` (`compose.go`),
`cmd/duq/install.go`. Tests: `test/compose/status_test.go`, the dialogue of the stack on the real Docker Compose.
Configuration: none. Dependencies: none. Migrations: none.
