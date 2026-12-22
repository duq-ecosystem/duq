A refactoring: every test that passed before passes after.

## 1. The installer is told the terminal once

- [x] 1.1 `compose.Stack.Terminal` is deleted; the installer tells each dialogue of the stack what
  `Options.Terminal` says (the test of `Pipeline: An engine that keeps no sign-in is signed in on a terminal only`
  reads the terminal the dialogue was given)
- [x] 1.2 `Stack.Dialogue` on the real Docker Compose, which no test ran: an exit status 130 is
  `ErrDialogueInterrupted`, any other end is as it is (a regression test in `test/compose`)

## 2. One interface of the screen

- [x] 2.1 `install.Dialogue` and `install.Steps` are deleted; `install.Screen` declares their methods

## 3. The checks

- [x] 3.1 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...` and
  `openspec validate --all --strict` pass
