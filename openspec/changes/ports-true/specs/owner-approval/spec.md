## REMOVED Requirements

### Requirement: The port agent.Gate
**Reason**: `agent.Gate` is an interface with one implementation, `approval.Gate`, and no double: every test of the
application builds the real gate over the tools in memory. `internal/agent` imports `internal/approval` already.
**Migration**: `The application holds the gate itself` keeps what the application asks of the gate and the scenario
of the identifiers.

### Requirement: The port approval.Recorder
**Reason**: `Record` returns no error any more, so its scenario `Pipeline: A recorder that fails fails the call` has
no subject.
**Migration**: `The port approval.Recorder records without failing` holds the port and its scenario.

## ADDED Requirements

### Requirement: The application holds the gate itself
`agent.Parts.Gate` SHALL be the gate, `*approval.Gate`, and `internal/agent` SHALL declare no interface for it. The
application asks it two things: `ForTurn`, the tools of one step, whose calls with consequences are recorded to the
recorder it is given, each named by the function of identifiers it is given; and `ExecuteApproved`, given a
`Pending`, the one way a tool with consequences reaches its provider. A provider's error is returned as it is.

#### Scenario: Pipeline: The approvals of a step are named by the turn and their order
- **GIVEN** an agent whose model calls two tools with consequences in the step of the turn whose `input.received`
  has the `seq` 7
- **WHEN** the step ends
- **THEN** the journal holds two `approval.requested` with the identifiers `7-1` and `7-2`

#### Scenario: The owner approves a call after the gate is given as itself
- **GIVEN** the production installation after the deployment of this change
- **WHEN** the owner asks Duq for an action whose tool has consequences and presses `Approve` on its card
- **THEN** the card's buttons are removed, the action runs once, and the owner receives Duq's answer

### Requirement: The port approval.Recorder records without failing
The gate SHALL record a pending call through `approval.Recorder`, whose `Record(p Pending)` is given the frozen
call: its identifier, the tool, the card's description and the arguments. `Record` SHALL take no context and return
nothing: recording is an append to the step's own list, which cannot fail. `Pending` is no stored form and carries
no JSON names: the journal's form is declared in `internal/agent/events.go`.

#### Scenario: Pipeline: A call with consequences is recorded frozen and its provider is not called
- **GIVEN** a gate with a recorder of the test, wrapping a provider that offers `delete_note` (`Consequences` true)
- **WHEN** `Call` is invoked for `delete_note` with `{ "path" : "old.md" }`
- **THEN** the recorder holds one `Pending` of `delete_note` with the arguments `{"path":"old.md"}` and the
  identifier the function of identifiers gave, the provider is called zero times, and the result is
  `Confirmation requested from the owner in the chat; the action has not run yet.`

## MODIFIED Requirements

### Requirement: The package internal/approval
`internal/approval` SHALL import the standard library and `internal/tools` only, and SHALL be imported only by
`cmd/duq`, which builds the gate, by `internal/agent`, which holds it, and by the tests of `internal/discovery`,
which run the discovery over it. It offers `NewGate`, which wraps a provider, `ForTurn` and `ExecuteApproved`, and
holds no state between steps. It SHALL call `panic` nowhere: `ForTurn` checks neither argument, its one caller gives
both.

#### Scenario: Pipeline: The import rules of the gate hold
- **WHEN** `golangci-lint run` runs in the pipeline
- **THEN** it passes, and a non-test file of `internal/approval` that imports another package of this module than
  `internal/tools`, or that calls `panic`, fails it
