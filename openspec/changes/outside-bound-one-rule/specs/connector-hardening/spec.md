## MODIFIED Requirements

### Requirement: What a server sends is bounded

Duq SHALL read at most `DUQ_CONNECTORS_TOOLS_LIMIT` tools of a server and say how many more it lists; SHALL leave
out, and name, a tool read whose description or schema is longer than `DUQ_CONNECTORS_TEXT_LIMIT` bytes; SHALL cut
a call's result, the whole text the model reads of it, at the last whole character within
`DUQ_CONNECTORS_RESULT_LIMIT` bytes and say so; and SHALL fail a call whose response is longer than
`DUQ_CONNECTORS_BODY_LIMIT` bytes.

#### Scenario: Pipeline: Tools past the bounds are left out
- **GIVEN** the limits 2 and 100, and a server that lists `a`, `b` with a description of 200 bytes, `c` and `d`
- **WHEN** it is connected
- **THEN** `a` is kept, and the text ends with `Left out: b, 2 more`

#### Scenario: Pipeline: The tools past the limit are counted and not named
- **GIVEN** the limit 2, and a server that lists `a`, `b` and `c`
- **WHEN** it is connected, and then refreshed
- **THEN** `a` and `b` are kept, the text of the connection holds the line `Left out: 1 more`, and the text of the
  refresh ends with it

#### Scenario: Pipeline: A long result is cut
- **GIVEN** the limit 10 and a tool whose result is 25 bytes of ASCII
- **WHEN** it is called
- **THEN** the result is its first 10 bytes and `… (cut: the result was 25 bytes)`

#### Scenario: Pipeline: A long result of structured content is cut
- **GIVEN** the limit 10 and a tool whose result holds no content and the structured content `{"a": "0123456789"}`
- **WHEN** it is called
- **THEN** the result is `{"a":"0123… (cut: the result was 18 bytes)`

#### Scenario: Pipeline: A response past the bound fails the call
- **GIVEN** the limit 1000 and a server whose response is longer
- **WHEN** a tool is called
- **THEN** the result is the error
  `<title> did not answer: the answer is longer than the 1000 bytes Duq reads`

### Requirement: The errors of a bounded answer

`internal/connectors` SHALL name `TooLargeError`, whose text is `the answer is longer than the <n> bytes Duq reads`,
and the one reader of a bounded body, `Bounded`: a read past the bound is that error. The clients of the servers,
of the registry and of the hub SHALL read a body through it. The client of the servers SHALL give a response past
its bound as a failure with that cause, which the manager SHALL tell as every failure of a server.

#### Scenario: Pipeline: A response past the bound is too large with the bound
- **GIVEN** a client of the servers with the bound of 1000 bytes, and a server whose response is longer
- **WHEN** a tool of it is called
- **THEN** the call returns a failure of the kind `Answered` whose cause is the `TooLargeError` of 1000, with the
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

### Requirement: The registry's answer is bounded

The client of the registry SHALL read at most `DUQ_CONNECTORS_BODY_LIMIT` bytes of an answer of the registry, and
SHALL fail a request whose answer is longer with the `TooLargeError` of that bound.

#### Scenario: Pipeline: An answer of the registry past the bound fails the request
- **GIVEN** a client of the registry with the bound of 100 bytes, and a registry whose answers are longer
- **WHEN** the registry is searched, and a server is asked of it by name
- **THEN** each returns no entry and an error in which `errors.Is` finds the `TooLargeError` of 100
