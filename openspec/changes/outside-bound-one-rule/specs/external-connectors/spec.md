## MODIFIED Requirements

### Requirement: The port connectors.Servers

`Tools`, `Call` and `SignIn` (`connector-sign-in`) of `connectors.Servers` SHALL each return one of three: the
result; a `connectors.Failure` with its cause, of the kind `Refused` for a 401, `Answered` for an answer Duq cannot
go on with, `Unreachable` for none; or an error, Duq's own failure, a session without any exchange included. The
cause of a response past the bound SHALL be a `TooLargeError`. An error another requirement names for what a server
did is that cause.

#### Scenario: Pipeline: The client of the servers names what a server answered
- **WHEN** the client of `internal/connectors/mcp` reads the tools of a server of two pages, of one that answers
  401, and of one whose response is past the bound
- **THEN** it returns the tools of both pages, sent the server's headers; a failure of the kind `Refused`; and a
  failure of the kind `Answered` whose cause is the `TooLargeError` of the bound

#### Scenario: Pipeline: The servers in memory and the client of the servers keep one contract
- **WHEN** the suite of the port `Servers` of `connectorstest` runs against the servers in memory and against the
  client of `internal/connectors/mcp` over a server of the test
- **THEN** every case passes for both: the tools a server lists are returned; a call returns the server's result
  for the tool and the arguments it was sent; a server that answers 401 is a failure of the kind `Refused`; a server
  that answers with an error of its own is one of the kind `Answered`; a server that cannot be reached is one of the
  kind `Unreachable`; a sign-in over `sse` is a failure whose cause is `ErrNoSignIn`; a sign-in gives `fetch` a link
  with its state, keeps the grant by `Keep` and returns the tools; a `RefusalError` of `fetch` is the cause of the
  sign-in's failure; and the error of a `Keep` that fails, and of a `fetch` that fails otherwise, is in the error of
  the sign-in, which returns no failure

#### Scenario: Pipeline: A renewal the store fails is the call's error
- **GIVEN** a kept grant whose token has expired, and `Grants` whose `Renew` returns an error of its own
- **WHEN** the client of `internal/connectors/mcp` calls a tool
- **THEN** `errors.Is` finds that error in the error of the call, and the call returns no failure

#### Scenario: Pipeline: A sign-in names a response past the bound as every method does
- **GIVEN** the client of `internal/connectors/mcp` with a bound of 10 bytes, and a server that asks for no sign-in
- **WHEN** `SignIn` is called for it
- **THEN** no code is fetched, and the cause of the failure is the `TooLargeError` of 10

#### Scenario: Pipeline: An answer that is not one of MCP is the server's failure
- **GIVEN** a server that answers every request with the status 200 and a page of HTML
- **WHEN** the client of `internal/connectors/mcp` reads its tools
- **THEN** it returns a failure of the kind `Answered` and no error
