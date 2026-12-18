## MODIFIED Requirements

### Requirement: The installer starts Duq

The installer SHALL give the gateway the node's key, start the stack and wait until it is healthy, then SHALL put the
node program into the install directory and install the node, and SHALL print `Duq is installed.` It SHALL generate
`DUQ_NODE_KEY` when no existing `.env` holds it, and SHALL keep an existing one. A step that fails SHALL end the
installer with a non-zero status and the output of the failed step.

#### Scenario: Install starts the stack and the node
- **WHEN** `duq install` runs
- **THEN** it has run, in this order: `duq-gateway node --name <DUQ_NODE_NAME>` in the gateway's container with the
  key of `.env` on standard input, the stack start that waits for health, the copy of the node program out of the
  core's container, the node's installation with the `.env` of the install directory
- **AND** it exits with 0 after printing the closing line `Duq is installed.`

#### Scenario: Pipeline: The node's key is generated once
- **GIVEN** an empty install directory
- **WHEN** `duq install` has written `.env`, and then runs again there
- **THEN** `.env` holds a `DUQ_NODE_KEY` of 64 hexadecimal digits, the same after the second run

#### Scenario: Failed stack start fails the install
- **GIVEN** a stack that does not start
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status, and has neither installed the node nor printed the closing line

#### Scenario: Extra argument after install
- **WHEN** `duq install extra` runs
- **THEN** it exits with a non-zero status and prints `duq: unexpected argument: extra`
