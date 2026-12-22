## REMOVED Requirements

### Requirement: The port approval.Recorder records without failing
**Reason**: `approval.Recorder` is an interface of one method with one implementation, a list of the application,
and a copy in each of two tests; a function does the same. The identifier of an approval is the application's: the
gate named a pending call only by a function the application gave it.
**Migration**: `The gate gives a pending call to the function of its step` holds what is recorded and the scenario.

## ADDED Requirements

### Requirement: The gate gives a pending call to the function of its step
The gate SHALL give a call with consequences, frozen, to the function `ForTurn` is given, `func(Pending)`, in the
order of the calls: the tool, the card's description and the arguments. The function takes no context and returns
nothing. `Pending` SHALL carry no identifier: an approval is named by the application. `Pending` is no stored form
and carries no JSON names: the journal's form is declared in `internal/agent/events.go`.

#### Scenario: Pipeline: A call with consequences is recorded frozen and its provider is not called
- **GIVEN** a gate whose step's function appends to a list of the test, wrapping a provider that offers
  `delete_note` (`Consequences` true)
- **WHEN** `Call` is invoked for `delete_note` with `{ "path" : "old.md" }`
- **THEN** the list holds one `Pending` of `delete_note` with the arguments `{"path":"old.md"}`, the provider is
  called zero times, and the result is
  `Confirmation requested from the owner in the chat; the action has not run yet.`

## MODIFIED Requirements

### Requirement: The application holds the gate itself
`agent.Parts.Gate` SHALL be the gate, `*approval.Gate`, and `internal/agent` SHALL declare no interface for it. The
application asks it two things: `ForTurn`, the tools of one step, whose calls with consequences are given to the
function it is given; and `ExecuteApproved`, given a `Pending`, the one way a tool with consequences reaches its
provider. The application SHALL name the approvals of a step `<seq>-<n>`, by the turn and their order, when the
step ends. A provider's error is returned as it is.

#### Scenario: Pipeline: The approvals of a step are named by the turn and their order
- **GIVEN** an agent whose model calls two tools with consequences in the step of the turn whose `input.received`
  has the `seq` 7
- **WHEN** the step ends
- **THEN** the journal holds two `approval.requested` with the identifiers `7-1` and `7-2`

#### Scenario: The owner approves a call after the gate is given as itself
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the owner asks Duq for an action whose tool has consequences and presses `Approve` on its card
- **THEN** the card's buttons are removed, the action runs once, and the owner receives Duq's answer

### Requirement: The package internal/approval
`internal/approval` SHALL import the standard library and `internal/tools` only, and SHALL be imported only by
`cmd/duq`, which builds the gate, by `internal/agent`, which holds it, and by the tests of `internal/discovery`,
which run the discovery over it. It offers `NewGate`, which wraps a provider, `ForTurn` and `ExecuteApproved`, and
holds no state between steps. It SHALL call `panic` nowhere: `ForTurn` does not check its argument, its one caller
gives it.

#### Scenario: Pipeline: The import rules of the gate hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/approval` that imports another package of this module than
  `internal/tools`, or that calls `panic`, fails it
