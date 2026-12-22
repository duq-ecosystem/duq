## Why

The audit of 22.12.2026 found four places of one origin: the agent relies on something a port does not say, the
port's double in memory cannot hold the state that would show it, and the tests of a rule stand in its middle, so
that the rule's edge may be written wrong with every test green.

- **The engine port does not say that a step's tool calls do not overlap.** The agent gathers the approvals a step
  asked for without a lock and names them by their order (`<seq>-1`, `<seq>-2`). The native adapter and the remote
  client give the provider one call at a time; `engine.Request.Tools` says nothing of it, and nothing fails an
  adapter that gives two.
- **The identity in memory can hold nobody but the owner.** `identity.User.Owner` may be false for a person Duq
  knows, by the type and by the table `users`. The agent serves `known && user.Owner`; written `known || user.Owner`
  it passes every test, because in no test the two differ.
- **A start reads the session of a turn that is finished and not yet answered at no test.** A turn that was running
  when the core stopped is run again in a new session; `started && !finished` written `started || !finished` drops
  the session of every open turn and passes every test.
- **A compaction is tested with fewer and with more earlier turns than it keeps, never with as many.** `len(turns) >
  keep` written `>=` reads the turn at index -1 and stops the core when the context holds exactly
  `DUQ_CONTEXT_KEEP_TURNS` turns.
- **A summary without text has a scenario and no test** (`Empty summary fails the turn` of `context-compaction`).

## What Changes

- `engine.Request.Tools` says what the agent relies on: it is given the tool calls of a step one after the other, in
  the order the model made them, never two at once.
- `enginetest.Contract` gains the case of a step whose model call calls a tool twice, on a provider that fails a
  call that runs beside another. Every case of the suite runs in a bubble of `testing/synctest`, and a call of the
  suite's provider returns once everything else in the bubble waits: a second call made beside it has begun by
  then, so the case fails an adapter whose calls overlap every time, not when the scheduler happens to show it.
- `identity.Identity.Resolve` says that the user it returns may be a person who is not the owner.
- `identitytest.Identity` gains `Know`, which makes an account that of a person who is not the owner. The contract
  of the port runs on the identity in memory a second time, beside such a person.
- Tests of the agent at the edge of each rule: a person Duq knows who is not the owner sends a text, presses an
  approval card and presses a choice; a start on a finished turn whose answer was not sent; a compaction that keeps
  as many turns as came before; a summary without text.

No line of the working code changes but the two comments of the ports. Nothing the owner observes changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-native`: the port's promise of a step's tool calls, and its case of the suite.
- `owner-identity`: a person Duq knows who is not the owner is a stranger, and the double holds one.
- `telegram-text-turn`: a start keeps the session of a finished turn whose answer was not sent.
- `context-compaction`: a compaction that keeps as many turns as came before.

## Requirements of open changes this change builds on

None: every requirement of this change is added, and no requirement of an open change is modified.
`engine-isolation`, `The remote client runs a step's tool calls one after the other`, stays as it is: it says how
the remote client keeps the promise the port now states.

## Impact

Code: `internal/engine/engine.go` and `internal/identity/identity.go` (one sentence each);
`internal/engine/enginetest/suite.go`; `internal/identity/identitytest`; test files of `internal/agent`.

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No lock around the approvals the agent gathers, and no check of an overlap in the gate: the promise is the
  port's, and the suite holds every implementation to it.
- No method of the port `identity.Identity` that makes a person who is not the owner, and no case of the port's
  contract for one: no capability creates such a person yet, so the adapter of Postgres has no way to hold one
  but a row written past the port. The test of the agent is the holder until a capability adds other people.
- No change of how the bridge of a vendor's runtime calls the provider it is given inside `duq engine`. There the
  provider is the remote server's, which takes calls at once and matches each to its result (`engine-isolation`);
  the core's provider is reached through the remote client alone.
- No test of a compaction that fails twice in a row: the project owner decided that a failed compaction fails its
  turn and nothing more, and a test of a case nobody has seen would pin behaviour nobody asked for.
- No test of the marker line with white space after it: `silence-never-shown` wrote it.
