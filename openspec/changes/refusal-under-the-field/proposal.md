## Why

The installer asked until an answer was accepted by two mechanisms, with two drawings. A refused channel credential
was shown under its field, which stayed (`Screen.Ask` with a `Check`). A refused sign-in of the engine was shown as
`✗ <refusal>` above a new field, by a loop of its own (`provision.SignIn`) over two sign-in screens of their own
(`plainSignIn`, `styledSignIn`). `installer-one-dialogue` left the second one because requirements in force stated
it. The decision of 2026-12-22, by the owner's measure: one mechanism and one drawing for every question of the
installer and of `duq login`, done by the terminal library's own validation of a field, with the library's spinner
while a check talks to the provider and a clear mark once the answer is accepted.

## What Changes

- Every question on a terminal is one drawing: the field with the help of its keys; while the answer is checked,
  the field stays and the steps' spinner turns under it beside `Checking the answer`; a refused answer stays in the
  field with the refusal under it; an accepted answer leaves `✓ <accepted>` in place of the field.
- The engine's sign-in question is one more question of `Screen.Ask`; its check is the provider's acceptance.
  `adapter.Dialogue.Ask` takes the check; `adapter.Secret.Login` asks one question and holds no loop.
- The loop of `provision.SignIn`, `provision.Screen.Refused`, `plainSignIn`, `styledSignIn`, the plain `until`,
  `notEmpty` and `Styled.form` are deleted. `provision.SignIn` stays as the use case of `duq login`: the steps, the
  runtime's own sign-in once, then the adapter's `Login`.
- Without a terminal one rule: the prompt, a refused answer as a line and the prompt again, nothing for an accepted
  answer.

What stays apart, because it is a real difference: `RuntimeSignIn`, a vendor's own screen on the owner's terminal
before Duq's question; and `Dialogue.Check`, the spinner step of a sign-in that asks nothing (Antigravity).

### Texts the owner is shown, before → after

| Where | Before | After |
|---|---|---|
| Refused key or token of a sign-in, terminal | `✗ <refusal>` on a row above a new, empty field | ` * <refusal>` under the same field, which keeps the answer |
| Check of the channel's token, terminal | nothing while Telegram is asked | `Checking the answer` beside the spinner under the field |
| Check of a key or token, terminal | the field leaves; a spinner step `Checking the answer` | the field stays; `Checking the answer` beside the spinner under it |
| Accepted channel token, terminal | the field leaves, nothing in its place | `✓ Telegram bot token` |
| Answered menu, terminal | the menu leaves, nothing in its place | `✓ Channel: <option>`, `✓ Engine: <option>` |
| Accepted key or token of a sign-in, terminal | `✓ Signed in` | `✓ Signed in` (unchanged) |
| Empty answer of a sign-in, no terminal | the prompt again, silently | `The answer is empty.` and the prompt again |
| Answer to a menu that names no option, no terminal | the prompt again, silently | `Answer with a number from 1 to <n>.` and the prompt again |
| Accepted key or token of a sign-in, no terminal | `Signed in` | nothing (as for the channel's token) |

## What is stored

Nothing. No table, file or variable is added, changed or removed. A refused answer lives in the field of the
terminal until the owner replaces it or the question ends.

## Deliberately absent

- No limit of answers, no pause between them, no retry library.
- No new dependency: `charm.land/huh/v2`, `charm.land/bubbletea/v2`, `charm.land/bubbles/v2` and
  `charm.land/lipgloss/v2` are in use already.
- No clearing of a refused answer by Duq: the field keeps it for the owner to correct, as the library does; a token
  pasted row by row is completed by typing the next row after the first.
- No validation while typing: an answer is checked when it is submitted.

## Requirements of open changes this change builds on

| Requirement | Latest text in |
|---|---|
| `install`: `The port Screen of the installer asks and steps` | `installer-one-dialogue` |
| `install`: `The screens of the pairing and of a sign-in` | `install-faults` |
| `install`: `Without a terminal the installer prints plain lines`, `The package internal/provision` | `sign-in-return` |
| `install`: `The use cases of internal/provision` | `status-of-the-store` |
| `architecture`: `The installer is an application with its ports` | `sign-in-return` |
| `architecture`: `A package only some import is imported only by them, in tests too` | `ports-true` |
| `engine-claude`: `The Claude token is asked in Duq's field` | `claude-signin-explained` |
| `engine-native`: `The key is the sign-in of the native engine` | `status-of-the-store` |

## Impact

`internal/install` (`Question.Accepted`), `internal/install/screen`, `internal/provision`,
`internal/engine/adapter`, `internal/engine/enginetest`, `internal/engine/claude`, `internal/engine/native`
(comments and tests), `cmd/duq/login.go`, `.golangci.yaml` (two exemptions of tests removed), `AGENTS.md`.
