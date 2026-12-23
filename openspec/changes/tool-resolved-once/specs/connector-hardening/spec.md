## MODIFIED Requirements

### Requirement: The errors of a bounded answer

`internal/connectors` SHALL name `TooLargeError`, whose text is `the answer is longer than the <n> bytes Duq reads`,
and the one reader of a bounded body, `Bounded`: a read past the bound is that error. The clients of the servers,
of the registry and of the hub SHALL read a body through it. The client of the servers SHALL give a response past
its bound as a failure with that cause, which the manager SHALL tell as every failure of a server.

#### Scenario: Pipeline: A response past the bound is too large with the bound
- **GIVEN** a client of the servers with the bound of 1000 bytes, and a server whose response is longer
- **WHEN** a tool of it is called
- **THEN** the call returns a failure that is not `Refused` whose cause is the `TooLargeError` of 1000, with the
  text `the answer is longer than the 1000 bytes Duq reads`

#### Scenario: Pipeline: An outcome of the hub past the bound names the bound
- **GIVEN** a client of the hub with the bound of 64 bytes, and a wait whose body is an object of 100 bytes
- **WHEN** `Await` reads it
- **THEN** it returns an error that carries `connectors.ErrReturn`, whose text is
  `the return of the sign-in failed: the answer is longer than the 64 bytes Duq reads`, and `ready` was called once

#### Scenario: Pipeline: A body of exactly the bound is read whole
- **GIVEN** a client of the hub whose bound is the length of the outcome the hub answers
- **WHEN** `Await` reads it
- **THEN** it returns the authorization of that outcome and no error
