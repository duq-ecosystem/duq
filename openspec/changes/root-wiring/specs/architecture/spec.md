## ADDED Requirements

### Requirement: The composition roots hold wiring only

A composition root SHALL read configuration, build adapters and hand them to the application. The pairing of the
owner SHALL be a package of its own that the composition root calls. Where an engine's sign-in is kept SHALL be
decided in one place.

#### Scenario: Pipeline: A person who sends the pairing code becomes the owner

- **WHEN** the pairing is given a code and a person sends that code in the channel
- **THEN** the identity holds that person's account as the owner's, and the person is returned

#### Scenario: Pipeline: The sign-in of an engine has one place

- **WHEN** the place of an engine's sign-in is asked for an adapter without credentials, with a runtime, and without
  one
- **THEN** it is nowhere, the file of the engine's directory, and the store of secrets

### Requirement: The installer reaches the outside through what it is given

The installer and its screen SHALL take the environment and the HTTP transport they use from their options.

#### Scenario: Pipeline: The installer reads no environment of its own

- **WHEN** the linter runs
- **THEN** it refuses a call of `os.Environ` or `os.Getenv` and a use of `http.DefaultTransport` or
  `http.DefaultClient` under `internal/install`

#### Scenario: The owner switches the engine and back

- **WHEN** the owner sends `/engine`, chooses another engine, sends a message, and chooses the first engine again
- **THEN** Duq answers on the chosen engine, and after the second choice on the first engine
