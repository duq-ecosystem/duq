## MODIFIED Requirements

### Requirement: The port connectors.Servers

`Tools`, `Call` and `SignIn` (`connector-sign-in`) of `connectors.Servers` SHALL each return one of three: the
result; a `connectors.Failure` with its cause, `Refused` for a 401 and not `Refused` for any other answer Duq cannot
go on with and for none; or an error, Duq's own failure, a session without any exchange included. The
cause of a response past the bound SHALL be a `TooLargeError`. An error another requirement names for what a server
did is that cause.

#### Scenario: Pipeline: The client of the servers names what a server answered
- **WHEN** the client of `internal/connectors/mcp` reads the tools of a server of two pages, of one that answers
  401, and of one whose response is past the bound
- **THEN** it returns the tools of both pages, sent the server's headers; a failure that is `Refused`; and a
  failure that is not `Refused` whose cause is the `TooLargeError` of the bound

#### Scenario: Pipeline: The servers in memory and the client of the servers keep one contract
- **WHEN** the suite of the port `Servers` of `connectorstest` runs against the servers in memory and against the
  client of `internal/connectors/mcp` over a server of the test
- **THEN** every case passes for both: the tools a server lists are returned; a call returns the server's result
  for the tool and the arguments it was sent; a server that answers 401 is a failure that is `Refused`; a server
  that answers with an error of its own, and a server that cannot be reached, are each a failure that is not
  `Refused`; a sign-in over `sse` is a failure whose cause is `ErrNoSignIn`; a sign-in gives `fetch` a link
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
- **THEN** it returns a failure that is not `Refused` and no error

### Requirement: The model reads the content of a tool's result

The result of a server's tool SHALL be one text, a line for each content in the server's order: a text, and an
embedded resource with text, is its text; an image is `[image]`; audio is `[audio]`; a resource link is
`[resource_link] <uri> <name>`; an embedded resource with binary data is `[resource] <uri>`. A result with structured
content and no content SHALL be that content's JSON on one line. Any other content, and an embedded resource with no
resource, SHALL be the server's failure.

#### Scenario: Pipeline: Every kind of content is its line

- **GIVEN** a tool whose result holds, in this order, the text `first`, an image, audio, a resource link of the
  address `file:///a` and the name `a.txt`, an embedded resource of the address `file:///b` with the text `b`, an
  embedded resource of the address `file:///c` with binary data, and the text `second`
- **WHEN** it is called
- **THEN** the result is the seven lines `first`, `[image]`, `[audio]`, `[resource_link] file:///a a.txt`, `b`,
  `[resource] file:///c`, `second`

#### Scenario: Pipeline: Structured content alone is its JSON

- **GIVEN** a tool whose result holds no content and the structured content `{"t": "<a>", "n": 1.50}`
- **WHEN** it is called
- **THEN** the result is `{"n":1.50,"t":"<a>"}`: no white space between the tokens, the members ordered by name, the
  number as the server wrote it, and `<` and `>` as they are

#### Scenario: Pipeline: A result that holds nothing is the empty text

- **GIVEN** a tool whose result holds no content and no structured content
- **WHEN** it is called
- **THEN** the result is the empty text

#### Scenario: Pipeline: Structured content beside content is not read

- **GIVEN** a tool whose result holds the text `one` and the structured content `{"a": 1}`
- **WHEN** it is called
- **THEN** the result is `one`

#### Scenario: Pipeline: An embedded resource without a resource is the server's failure

- **GIVEN** a tool whose result holds an embedded resource that holds no resource
- **WHEN** it is called
- **THEN** the call returns a failure that is not `Refused` with the cause
  `a tool's result holds a resource without its contents`
