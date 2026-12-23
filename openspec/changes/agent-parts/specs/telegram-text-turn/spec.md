## MODIFIED Requirements

### Requirement: The application is made of parts with one duty each
`internal/agent` SHALL hold one part per duty, one file each: `ledger.go`, the one appender of the journal and its
fold; `intake.go`, the owner check of everything inbound; `turns.go`, the turn loop and the delivery; `events.go`,
every event's stored form and fold; `context.go`, what the model is given; `notice.go`; `agent.go`, which builds,
starts and runs them; and the files the other capabilities of this package state. No part but the ledger SHALL
read a field of `state` or `ledger`.

#### Scenario: Pipeline: A repeated origin is kept once by the ledger
- **GIVEN** an agent whose journal holds the `input.received` with the origin `telegram:7`
- **WHEN** the channel hands over the owner's message `7` again
- **THEN** handing it over succeeds, the journal holds one `input.received` of that origin, and no turn starts
