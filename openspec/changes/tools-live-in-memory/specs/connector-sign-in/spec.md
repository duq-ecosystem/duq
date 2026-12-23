## MODIFIED Requirements

### Requirement: A sign-in that ended is asked for again

When a connected server answers 401 to a call, the result of the call SHALL be
`<title> asks for a sign-in again. The owner opens: <URL>`, and the connector and the decisions about its tools
SHALL stay. When it answers 401 to a listing, its tools SHALL be absent, `/connectors` SHALL say that it did not
answer, and connecting it again SHALL give the same text with its link. After the owner signs in, the notice SHALL
be `"<title>" is signed in.`.

#### Scenario: Pipeline: A call of a server that signed Duq out gives a link
- **GIVEN** a connected server whose list is held and that answers 401 to a call, with a kept token that cannot be
  renewed
- **WHEN** one of its tools is called
- **THEN** the result is `<title> asks for a sign-in again. The owner opens: <URL>`, and the connector keeps the
  decisions about its tools
- **AND** after the callback with an accepted code the notice is `"<title>" is signed in.`

#### Scenario: Pipeline: Connecting a connected server that signed Duq out gives a link
- **GIVEN** a connected server whose list is not held and that answers 401 to its listing
- **WHEN** the provider lists its tools, and then the server is connected again
- **THEN** the list holds no tool of it and begins no sign-in, and the text of the connection is
  `<title> asks for a sign-in again. The owner opens: <URL>`

### Requirement: Every word from outside is quoted in a notice

In a notice, every word that comes from a server, from the registry or from an authorization server SHALL be written
in Go's quoted form, each in a frame of its own, so that no line break or bracket of it can pose as a line of Duq:
the title, the connector's name, the names of the tools, the code and the description of a refusal, the text of
another failure of the server. The answer of the request that began a sign-in stays as it was.

#### Scenario: Pipeline: The names of a signed-in server are quoted in the notice
- **GIVEN** a sign-in under way, whose link was given, to `srv.test`, which lists `find` and `search`
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the notice is `"srv.test" is connected as "srv-test" with 2 tools: "find, search".` and the line
  `Every tool asks the owner before it runs.`

#### Scenario: Pipeline: A failure of the server is quoted in the notice
- **GIVEN** a sign-in under way, whose link was given, to `srv.test`, whose sign-in then fails with a text of three
  lines
- **WHEN** the callback comes with its `state` and a code
- **THEN** the notice is `"srv.test" did not sign in: ` followed by that text quoted, one line, each line break the
  two characters `\n` inside the quotes
