## MODIFIED Requirements

### Requirement: The port connectors.Servers

`connectors.Servers` SHALL be what Duq asks of a connected server, by three methods. `Tools` returns the tools the
server lists, every page. `Call` calls one tool with its arguments. `SignIn` is stated in `connector-sign-in`.
`Tools` and `Call` SHALL return `ErrUnauthorized` for a server that answered 401. Each SHALL return an error that
wraps `ErrTooLarge` for a response past the client's bound, and an error whose chain holds the error the server's
`Grants` returned.

#### Scenario: Pipeline: The client of the servers names what a server answered
- **WHEN** the client of `internal/connectors/mcp` reads the tools of a server of two pages, of one that answers
  401, and of one whose response is past the bound
- **THEN** it returns the tools of both pages, sent the server's headers; `ErrUnauthorized`; and an error for which
  `errors.Is(err, ErrTooLarge)` holds

#### Scenario: Pipeline: The servers in memory and the client of the servers keep one contract
- **WHEN** the suite of the port `Servers` of `connectorstest` runs against the servers in memory and against the
  client of `internal/connectors/mcp` over a server of the test
- **THEN** every case passes for both: the tools a server lists are returned; a call returns the server's result
  for the tool and the arguments it was sent; a server that answers 401 is `ErrUnauthorized`; a sign-in over `sse`
  is `ErrNoSignIn`; a sign-in gives `fetch` a link with its state, keeps the grant by `Keep` and returns the tools;
  and `errors.Is` finds the error of a `Keep` that fails in the error of the sign-in

#### Scenario: Pipeline: A renewal the store fails is the call's error
- **GIVEN** a kept grant whose token has expired, and `Grants` whose `Renew` returns an error of its own
- **WHEN** the client of `internal/connectors/mcp` calls a tool
- **THEN** `errors.Is` finds that error in the error of the call, and the error is not `ErrUnauthorized`

#### Scenario: Pipeline: A sign-in names a response past the bound as every method does
- **GIVEN** the client of `internal/connectors/mcp` with a bound of 10 bytes, and a server that asks for no sign-in
- **WHEN** `SignIn` is called for it
- **THEN** no code is fetched, and the error is
  `answered with more than 10 bytes: the answer is longer than Duq reads`, in which `errors.Is` finds `ErrTooLarge`
