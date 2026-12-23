# Design: switch-all-or-nothing

## Commit-Last Switch in `internal/install`

1. `install.Stack.Compose` takes `envFile string` before `args []string`:
   `Compose(ctx context.Context, envFile string, args []string, stdout, stderr io.Writer) error`.
   In `internal/install/compose`, when `envFile != ""`, `Stack.Compose` passes
   `--env-file <filepath.Join(s.Dir, envFile)>` after `--project-directory <s.Dir>`.
   All callers outside `Switch` pass `".env"` (or `""` in `test/compose/input_test.go` where no `.env` exists).
2. In `internal/install/switch.go`:
   - Validate the target engine (`engineadapter.Named`) and read `.env` (`installed`).
   - If `existing[keyEngine] == name`, start the stack with `".env"` and `adapter`, then print `Engine: <name>\n`.
   - Otherwise:
     - Look up the old adapter (`engineadapter.Named(o.Engines, existing[keyEngine])`).
     - Validate runtime availability for the target adapter if `adapter.Runtime`.
     - Write the new configuration to `<dir>/.env.next` with mode `0600` using `replace` (`atomicfile.Write`).
     - Start the stack with `".env.next"` and `adapter`.
     - If `start` succeeds: rename `<dir>/.env.next` over `<dir>/.env` (`os.Rename`), then print `Engine: <name>\n`.
     - If `start` fails: remove `<dir>/.env.next` (`os.Remove`), restart the stack with `".env"` and `oldAdapter`, and
       return `errors.Join(err, rollbackErr)` without printing `Engine: <name>`.
3. Docker Compose container-ID stability:
   Verified on real Docker Compose (`test/compose`): starting with `--env-file <dir>/.env.next`, renaming `.env.next`
   over `.env`, and running `up -d` with `--env-file <dir>/.env` leaves container IDs unchanged.

## Command Begun Before (`internal/command`, `internal/agent`, `internal/command/enginecommand`)

1. `command.Call` gains `Again bool`: true when the command's turn already has `turn.started` in the journal.
2. `turns.command`:
   - Captures `again := t.started`.
   - Calls `tr.ledger.start(ctx, t)` before running the command so `turn.started` is durable in the journal before any
     side effect (such as asking the node to switch).
   - Passes `Again: again` in `command.Call`.
   - After `Run` returns (while `ctx.Err() == nil`), appends `fault.noted` (if any) and `turn.finished` via
     `tr.ledger.append(ctx, t.seq, records...)`.
3. `ledger.start`:
   - Clears `l.session = ""` on `t.started` only when `t.input.Kind != kindCommand`, because a command never calls the
     engine and must not discard a live engine session.
   - When `len(records) == 0` (already started and no trailing records), returns `nil` without calling `l.append`.
4. `enginecommand.Run`:
   - When `len(call.Words) == 1 && call.Words[0] != c.current`:
     - If `call.Again` is true, return
       `fmt.Errorf("the engine was not switched: Duq was started again and runs on %s", c.current)` without calling
       `switchTo`.
     - Otherwise send `Switching the engine to <engine>.`, call `c.switchTo(ctx, call.ID, engine)`.
     - If `ctx.Err() != nil`, return `nil` (core is stopping for the switch).
     - If `err != nil`, return `fmt.Errorf("the engine was not switched: %w", err)`.
     - If `err == nil`, return `errors.New("the engine was not switched: the stack was not started again")`.
   - Because `enginecommand.Run` returns an error on failure, `turns.command` logs `command failed`, records
     `fault.noted` (so the model sees it per `failures-seen`), and sends `/engine failed: the engine was not switched: ...`
     once to the owner.
