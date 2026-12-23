# Tasks: switch-all-or-nothing

- [x] 1. Verify on real Docker Compose that starting with `--env-file .env.next`, renaming `.env.next` over `.env`, and
  running `up -d` from `.env` leaves container IDs unchanged; add a `test/compose` test for it.
- [x] 2. Add `envFile string` to `install.Stack.Compose` and update `internal/install/compose`, `internal/install`,
  `cmd/duq`, and `test/compose`.
- [x] 3. Implement commit-last `install.Switch` using `.env.next`, atomic rename on success, and `.env.next` removal +
  rollback start on the old adapter on failure; update `internal/install/switch_test.go`.
- [x] 4. Add `Again bool` to `command.Call`, append `turn.started` before running a command in `turns.command`, preserve
  `l.session` for `kindCommand` in `ledger.start`, and update `internal/agent/command_test.go`.
- [x] 5. Update `enginecommand.Run` to reject `call.Again` on a mismatched engine and to return errors on failed
  switches; update `internal/command/enginecommand/enginecommand_test.go`.
- [x] 6. Run `go test -short -race -count=1 ./...`, `test/compose` switch test, `golangci-lint run`, and
  `openspec validate --all --strict`.

## Production verification

- [x] The switched engine is kept in the configuration alone
- [ ] An unknown engine is refused in the chat
- [x] A switch without the program that switches is refused in plain words
- [ ] A switch to another engine and back needs no sign-in
- [x] A switch to the engine that runs starts nothing anew
- [ ] A command sent during a turn answers after the turn
- [ ] A command cut short by a restart is answered after it
