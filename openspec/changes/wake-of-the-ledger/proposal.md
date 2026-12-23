## Why

A requirement in force of `telegram-text-turn`, "The application is made of parts with one duty each", says: "No part
but the ledger SHALL read a field of `state` or `ledger`." The runner, `(*Agent).run` of `agent.go`, read the field
`wake` of the ledger to wait for a new input, and then called `refresh` itself. The origin is that the ledger offered
its signal as a field and not as a method, so the one reader of the signal had nothing else to take.

Nothing the owner observes changes here: no requirement is added, changed or removed.

## What Changes

- The ledger gets `await`: it waits for a wake-up and folds what the journal has new into the state, and ends with the
  error of the context when the context ends first. It is the wait the runner wrote itself, moved whole.
- `(*Agent).run` calls `await` and reads no field of the ledger.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement changes.

## Impact

- Code: `internal/agent/ledger.go`, `internal/agent/agent.go`.
- Nothing new is stored. No dependency, process, table or mechanism is added.
