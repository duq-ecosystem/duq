# Proposal: switch-all-or-nothing

## Why

Today `duq switch <engine>` overwrites `.env` before starting the stack. If the new stack fails to start (for example,
the runtime's container fails healthcheck or the engine is misconfigured), `.env` already names the new engine while
the stack is broken or stopped, and the old engine is not brought back up.

Separately, when the core restarts while a `/engine <target>` command is open in the journal and the core comes back on
the old engine (for example after a rollback or a crash), the command has no way to tell whether it was already begun
before the restart, so it would ask the node to switch again in a loop. Also, `enginecommand.Run` currently replies and
returns `nil` on a failed switch instead of returning an error, so the failure is not noted to the model by
`failures-seen`.

## What Changes

- Make `duq switch <engine>` commit-last and all-or-nothing:
  - Write the new configuration to `.env.next` (mode `0600`) via `atomicfile`, leaving `.env` untouched.
  - Start the stack with `--project-directory <dir> --env-file <dir>/.env.next`.
  - On success, atomically rename `.env.next` over `.env` and print `Engine: <name>`.
  - On failure, remove `.env.next` and restart the stack from the untouched `.env` on the old engine adapter, joining
    any rollback error to the first error and printing nothing.
  - Switching to the engine `.env` already names starts the stack from `.env` as before.
- Add an explicit env file parameter to `install.Stack.Compose` (`Compose(ctx, envFile, args, stdout, stderr)`).
- Mark a command turn as started before running the command:
  - Add `Again bool` to `command.Call`.
  - `turns.command` appends `turn.started` before calling `Run`, passing `Again: t.started` (captured before the
    append), and appends `fault.noted` (if any) and `turn.finished` after `Run` returns.
  - `ledger.start` does not clear `l.session` for `kindCommand` turns.
- Update `enginecommand.Run`:
  - When `call.Again` is true and the target engine differs from the running engine, do not ask the node to switch;
    return `the engine was not switched: Duq was started again and runs on <current>`.
  - When a switch fails (node error or core still running after switch returned nil), return
    `the engine was not switched: <cause>` instead of replying and returning `nil`.

## What Is Stored

- No new database table, column, or event type.
- During a switch, `.env.next` (mode `0600`) exists in the install directory only while the new stack is starting, and
  is either renamed over `.env` on success or removed on failure.

## What Is Deliberately Absent

- No switch-state file or database row: `.env` remains the single source of truth for the configured engine, and
  `turn.started` in the journal records whether a command turn was already begun.
- No retry loop or automatic fallback engine.
