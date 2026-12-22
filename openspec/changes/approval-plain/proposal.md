## Why

The gate records a pending call through `approval.Recorder`, an interface of one method. It has one implementation
in the working code, a list of eight lines in `internal/agent`, and a copy in each of two tests. The gate also names
each pending call by a function of identifiers the application gives it, carried through three signatures, though
the n-th call recorded in a step is the n-th approval of that step. Both are more than the code needs: a function
records, and the application names the approvals of a step when the step ends.

## What Changes

- **BREAKING** (inside the module) `approval.Gate.ForTurn` takes `func(approval.Pending)`; the interface
  `approval.Recorder` is gone.
- `approval.Pending` has no field `ID`: the gate names nothing.
- `internal/agent`: `turnRecorder` and `ids` are gone; a step appends the pending calls to its own list, and
  `requestEvents` names them `<seq>-<n>` by the turn and their order, the names they had.
- The test of the gate that repeated a row of the table beside it is gone; the row carries the scenario's title.

No behaviour a user observes changes: the identifiers of the approvals in the journal and on the cards are the same.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `owner-approval`: the gate gives a pending call to a function; the application names the approvals.

## Impact

Code: `internal/approval`, `internal/agent/{agent,approval,turns}.go`, the tests of `internal/approval` and
`internal/discovery`, the row of `internal/approval` in `AGENTS.md`.
Stored: nothing changes; `approval.requested` holds the identifiers it held. Dependencies: none.

The delta is written against `owner-approval` as the change `ports-true` leaves it (`The application holds the gate
itself`, `The port approval.Recorder records without failing`): this change is archived after `ports-true`.

Deliberately absent: a check that the function given to `ForTurn` is not nil; its one caller gives it.
