## ADDED Requirements

### Requirement: A second address of a host is another server

A server the owner gives by an https address SHALL be named so that its name is not the name of a kept connector at
another address or of a shipped server. A connection whose name a kept connector holds at another address SHALL be
refused with a text that names the kept connector.

#### Scenario: Pipeline: An address of a connected host gets its own name

- **WHEN** a connector is kept at an https address, and the owner connects another address of the same host
- **THEN** the second server is resolved under another name, and the kept connector is not answered as connected

#### Scenario: Pipeline: An approved connection does not become another connector

- **WHEN** a connection is approved for a connector whose name is now kept at another address
- **THEN** Duq answers that the name is connected at another address, and connects nothing

#### Scenario: The owner connects a second address of a connected host

- **WHEN** the owner asks Duq to connect another https address of a host one connector is connected at, and approves
- **THEN** Duq does not answer that the server is already connected

### Requirement: A failure is told as what it is

The manager SHALL return a failure of the core as an error and tell only a failure of the server as text. A call or a
listing that the server answered SHALL be its result whatever the close of its session returns. A removed connector
SHALL leave no secret behind. A sign-in ended by the removal of its connector SHALL tell the owner nothing. A cut
result SHALL be valid UTF-8.

#### Scenario: Pipeline: A refresh fails as the core when the core fails

- **WHEN** the store of secrets fails at a refresh
- **THEN** the refresh returns the error, and no text that the server did not answer

#### Scenario: Pipeline: A name is not free when the store fails

- **WHEN** the store of connectors fails while a name is checked
- **THEN** the connection returns the error

#### Scenario: Pipeline: A removal that fails keeps no secret without its connector

- **WHEN** the store of secrets fails at a removal
- **THEN** the connector is still kept

#### Scenario: Pipeline: A removed connector ends its sign-in silently

- **WHEN** a connector with a sign-in under way is removed
- **THEN** the owner is told only that it is removed, and the connector is dropped once

#### Scenario: Pipeline: A result is cut between characters

- **WHEN** the bound of a result falls inside a character of several bytes
- **THEN** the kept text ends before that character
