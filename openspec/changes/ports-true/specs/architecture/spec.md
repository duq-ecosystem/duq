## MODIFIED Requirements

### Requirement: The name of a node is checked in one place

The port of the nodes SHALL offer a node's name and a node's key as values, `nodes.Name` and `nodes.Key`, each built
only by its parser; every program and adapter that takes a name or a key SHALL take the value, and none SHALL check
a text itself.

#### Scenario: Pipeline: The check takes a name of the pattern and refuses any other

- **WHEN** `nodes.ParseName` is given `server`, `my-laptop-2`, the empty name, `Server` and `a--b`
- **THEN** it returns a name for the first two and `nodes.ErrInvalidName` for the other three

#### Scenario: The node of the server stays connected under its name

- **WHEN** the core runs after the deployment and the owner sends `/engine` and presses the button of another engine
- **THEN** the core reaches the node `server` and Duq switches the engine as before

### Requirement: The node has an application package

What the node does for the core SHALL be the package `internal/node`, which imports no program of the machine and
no file. What the application asks of the machine SHALL be implemented in `internal/node/host`. `cmd/duq-node` SHALL
hold the configuration, the connection and the wiring, and no adapter.

#### Scenario: Pipeline: The node's application reaches nothing of the machine

- **WHEN** the linter runs
- **THEN** it refuses `os`, `os/exec`, `net` and `syscall` in `internal/node`, and `os/exec` and `net` in
  `cmd/duq-node`

### Requirement: A port holds only what the application asks

The packages `internal/engine` and `internal/channel` SHALL declare only what `internal/agent` asks of an engine and
of a channel. What an adapter declares to the composition root and the installer SHALL lie in a package below the
port that the application does not import. A package that takes a port SHALL take the port's interface: it SHALL
NOT declare a copy of a part of it. An interface SHALL have a second implementation: another adapter, or a double
the tests give it.

#### Scenario: Pipeline: The application cannot import what an adapter declares

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/engine/adapter` or `internal/channel/adapter` in `internal/agent`

#### Scenario: Pipeline: The summary block is in the request

- **WHEN** the agent runs a step of a conversation that has a summary
- **THEN** the request's summary is the block `<conversation_summary>` holding the summary

#### Scenario: Pipeline: The consumers of the ports run on the ports in memory
- **WHEN** the unit tests of `internal/api`, `internal/pairing` and `internal/nodes/link` run
- **THEN** the lookup of a node is given `nodestest.New()` as `nodes.Nodes`, the pairing `identitytest.New()` as
  `identity.Identity`, and the link `secretstest.New()` as `secrets.Store`, and all pass

### Requirement: The inner packages reach nothing of the machine

The entities, the ports and the applications SHALL NOT import `net`, `net/http`, `os`, `os/exec`, `database/sql` or
`syscall`; `internal/pairing`, `internal/command/enginecommand` and `internal/toolschema` are among them. An engine
adapter SHALL be imported only by `internal/engine/registry`.

#### Scenario: Pipeline: The linter refuses the machine in an inner package

- **WHEN** the linter runs
- **THEN** it refuses those imports in `internal/dialog`, every port, `internal/agent`, `internal/approval`,
  `internal/discovery`, `internal/connectors/manager`, `internal/pairing`, `internal/command/enginecommand` and
  `internal/toolschema`, and an import of an engine adapter elsewhere than the registry

#### Scenario: The owner is answered and offered the engines after the ports are narrowed

- **WHEN** the owner sends a message and then `/engine`
- **THEN** Duq answers, and offers the other engines

## ADDED Requirements

### Requirement: A package only some import is imported only by them, in tests too

For every package `AGENTS.md` says only named packages import, the linter SHALL hold one rule `only-<package>` that
refuses its import in every file, tests included, outside its own directory, the directories of those packages and
`test/`, whose two packages MAY import anything. A test that reaches across by a scenario's demand SHALL be named in
the row and in the rule. The rule `application-tests` SHALL NOT exist.

#### Scenario: Pipeline: A test that imports a package of the composition root alone fails the linter
- **WHEN** the linter checks a test file of `internal/api` that imports `internal/provision`, one of
  `internal/agent` that imports `internal/nodes/link`, and one of `internal/pairing` that imports
  `internal/secrets/postgres`
- **THEN** it fails for each, naming the package and who imports it

#### Scenario: Pipeline: The tests named in a row still import what the row names
- **WHEN** the linter runs over the repository
- **THEN** it is green with the tests of `internal/node` importing `internal/nodes/link`, the tests of
  `internal/discovery` importing `internal/approval`, the tests of `internal/engine/native` and
  `internal/engine/claude` importing `internal/provision`, and the tests of `internal/install/screen` importing
  `internal/engine/adapter`

### Requirement: The session of a runtime is an opaque value of the engine port

The engine port SHALL carry a runtime's session as a text the application does not read: `Reply.Session` is kept in
`model.replied` of the journal, the one place that outlives a restart (`A-6`), and given back as `Request.Session`
of the next step; an empty one means none. No code outside an engine adapter SHALL read, build or compare a session
but for emptiness, and `docs/architecture.md` `A-11` SHALL say so.

#### Scenario: Pipeline: The application returns the session it was given, unread
- **GIVEN** an agent whose engine in memory answers the first step with the session `kept`
- **WHEN** the owner sends a second message
- **THEN** the second step's request holds the session `kept`, and the journal's `model.replied` of the first turn
  holds `"session":"kept"`
