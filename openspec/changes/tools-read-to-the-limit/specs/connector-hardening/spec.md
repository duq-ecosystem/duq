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

## ADDED Requirements

### Requirement: The tools of a server are read up to a limit

`Tools` and `SignIn` of `connectors.Servers` SHALL take the limit of the tools to read, and return the definitions
of the first tools the server lists, at most the limit, and the number of the tools it lists past them, over every
page. Nothing of a tool past the limit SHALL be kept. The manager SHALL ask with `DUQ_CONNECTORS_TOOLS_LIMIT`, and
SHALL NOT count the tools again.

#### Scenario: Pipeline: The tools past the limit are counted and not returned
- **GIVEN** a server that lists the tools `a` and `b`
- **WHEN** the suite of the port `Servers` of `connectorstest` asks the servers in memory, and the client of
  `internal/connectors/mcp`, for its tools with the limit 1, and signs in to it with the limit 1
- **THEN** each returns the definition of `a` and one more
