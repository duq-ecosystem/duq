## ADDED Requirements

### Requirement: The ports of the connectors and their application are two packages

The package of the connectors' ports SHALL hold interfaces, values and their errors and SHALL import the standard
library and the tools port, whose result a call of a server returns. The application of the connectors SHALL be a package no adapter imports. Every interface of the
connectors SHALL have at most five methods.

#### Scenario: Pipeline: The ports of the connectors import no application

- **WHEN** the linter runs
- **THEN** it refuses, in `internal/connectors`, an import of anything but the standard library and `internal/tools`, and refuses an
  import of `internal/connectors/manager` anywhere but `cmd/duq`

#### Scenario: Pipeline: A name that is no tool is an error result

- **WHEN** the provider of the connectors is called with a name that is no tool
- **THEN** it returns the error result every provider of tools gives for an unknown tool, and no error

#### Scenario: Pipeline: Of two sessions only the first renews a token

- **WHEN** two sessions of one server find their token expired
- **THEN** the first renews it and keeps the grant, and the second takes the kept grant

### Requirement: The callback of a sign-in is the HTTP adapter's

The inbound HTTP adapter SHALL read the callback of a sign-in and answer the browser. The sign-ins SHALL hold no
HTTP.

#### Scenario: Pipeline: The callback answers the browser as before

- **WHEN** the public listener receives a callback with a known state and a code, with a known state and an error,
  and with an unknown state
- **THEN** it answers 200 `Signed in. Return to the chat with Duq.`, 200 `Not signed in: the service refused: <code>.
  Return to the chat with Duq.` with a code outside RFC 6749 §4.1.2.1 replaced by `invalid_request`, and 404
  `This sign-in link is no longer good. Ask Duq to connect the server again.`

#### Scenario: The owner manages and uses the connected servers as before

- **WHEN** the owner sends `/connectors`, asks for a tool of a server connected by a sign-in and approves its card,
  asks Duq to search the catalogue for a word, and asks Duq to switch a tool of a connector off and on again
- **THEN** the connectors are listed, the tool's answer follows the approval, servers of the registry are named, and
  the tool's state changes after each approval
