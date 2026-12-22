## Why

Two places the audit of 22.12 and the quality pass named:

- `Plain.reading` and the channel `Plain.read` in `internal/install/screen/plain.go` keep one read of the answers
  alive between two questions, for a question asked after one whose context was cancelled. No program asks such a
  question: every question is asked in the context of the command, which is cancelled once and ends the command.
  Only the test `TestTheQuestionAfterAnInterruptedOneGetsTheNextLine` reached the path; no scenario names it.
- `Bridge.Offer` in `internal/engine/mcpbridge/bridge.go` builds a list of the SDK's tools and a list of names in
  one loop, and reads the names back out of the first.

## What Changes

- A question of the plain screen reads its line by a read of its own; the flag, the kept channel and the test of the
  path that no program has are removed.
- `Offer` builds the names, and each tool of the SDK where it is registered.

## Capabilities

No requirement changes: the change declares no delta (`skip_specs`).

## Impact

Code: `internal/install/screen/plain.go` and its test, `internal/engine/mcpbridge/bridge.go`. Stored: nothing.
Dependencies: none.

Deliberately absent: `Display.Cols` and `Display.Rows` stay. They are the screen's ordinary input, the size of a
terminal the program is given; an option of the package that only a test sets would be the same seam, not exported.
`Styled.Ask` keeps the error of its check in a variable: a validator of `huh` returns only what the field shows, and
has no way to end the form. `claude.New`/`newEngine` and the same pair of the Antigravity adapter stay:
`adapter.Config` cannot carry the bridge's listener, which `internal/engine/adapter` may not import.
