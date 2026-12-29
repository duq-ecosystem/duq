## MODIFIED Requirements

### Requirement: The errors of a bounded answer

`internal/connectors` SHALL name `TooLargeError` (`the answer is longer than the <n> bytes Duq reads`) and `Bounded`, returning that error past the bound. The server, registry, and hub clients SHALL read non-streaming response bodies (`Content-Type` other than `text/event-stream`) through `Bounded` when `Body > 0`, leaving `text/event-stream` SSE streams unbounded. The server client SHALL report a response past its bound as a failure with that cause.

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

#### Scenario: Pipeline: An event-stream subscription outlives the response body limit
- **GIVEN** an MCP client configured with a `Body` limit smaller than the cumulative SSE traffic of a `subscriptions/listen` stream
- **WHEN** the server emits enough `notifications/resources/updated` events over `text/event-stream` to exceed `Limits.Body`
- **THEN** every notification is delivered without `TooLargeError` and the session stays open
