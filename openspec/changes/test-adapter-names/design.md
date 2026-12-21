## Context

`grep -rlwiE "native|claude|antigravity|telegram" --include=*_test.go` outside the engine adapters, the Telegram
adapter, `test/integration` and `test/compose` finds the files this change edits.

## Goals / Non-Goals

**Goals:** that search finds nothing.

**Non-Goals:** a change of working code, of what a test proves, or of the number of tests.

## Decisions

### D-1. Two replacements

- Where the code under test takes the name as a value and does not look it up (the store of secrets, the
  credentials, the link of the nodes, the engine command, the installer's screen, the remote engine, the node's
  switch), the literal becomes a name that is no adapter's: `one`, `two`, `three`, or `example`.
- Where the code under test builds a registered engine by its name (`cmd/duq`), the name comes from
  `registry.Names()` of `internal/engine/registry`, by a value of the test package beside the channel's name. A
  test that needs an engine with a particular property (with or without a runtime) selects it from the registry by
  that property, `Adapter.Runtime`, not by its name.

A text the test compares that holds a name is built from the same value.

## Risks / Trade-offs

A replaced literal can make a test prove less → no test is removed and each still fails when its code is broken
the way it failed before; the assertions keep their form.

## Migration Plan

One pull request; nothing is deployed differently.

## Open Questions

None.
