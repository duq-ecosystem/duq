## MODIFIED Requirements

### Requirement: The core runs every added channel
A registered messenger channel SHALL be added when the store of secrets keeps its credential under `channel/<name>` and the owner has an account in it. The core SHALL build every added messenger channel through its adapter, have its platform accept its credential, and run all of them. When `DUQ_VOICE_ADDR` is configured, `cmd/duq` SHALL also wire the built-in `node` channel (`internal/channel/node`) directly without requiring a secret in `secrets` or a row in `channel_accounts`.

#### Scenario: The owner talks to Duq as before
- **GIVEN** the production installation, where `telegram` alone is added
- **WHEN** the owner sends `hello`, and then asks for a tool with consequences and approves its card
- **THEN** each is answered in the same chat, and the tool runs once

#### Scenario: Pipeline: The core is given every added channel
- **GIVEN** the core's function with three channel adapters given by the test, `one`, `two` and `three`, the
  default channel `one`, the credentials of `one` and `two` kept, and an owner with accounts in `one`, `two` and
  `three`
- **WHEN** the core starts
- **THEN** it receives from `one` and `two`, and `three` was not built

#### Scenario: Pipeline: A channel without an account of the owner is not run
- **GIVEN** the same adapters, the credentials of `one` and `two` kept, and an owner with an account in `one` alone
- **WHEN** the core starts
- **THEN** it receives from `one` alone

#### Scenario: Pipeline: Node channel runs without channel_accounts or secrets
- **GIVEN** `internal/channel/node` wired into `agent.Parts.Channels`
- **WHEN** `Enqueue` submits a task for node `laptop`
- **THEN** `intake` resolves the sender directly to the owner without querying `channel_accounts` and appends `input.received` with `channel: "node"` and `node: "laptop"`
