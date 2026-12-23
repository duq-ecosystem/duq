## MODIFIED Requirements

### Requirement: Every word from outside is quoted in a notice

In a notice, every word that comes from a server, from the registry or from an authorization server SHALL be written
in Go's quoted form, each in a frame of its own, so that no line break or bracket of it can pose as a line of Duq:
the title, the connector's name, the names of the tools kept and left out, the code and the description of a
refusal, the text of another failure of the server. The answer of the request that began a sign-in stays as it was.

#### Scenario: Pipeline: The names of a signed-in server are quoted in the notice
- **GIVEN** the bounds of 2 tools and 300 bytes, and a sign-in under way, whose link was given, to `srv.test`, which
  lists `find`, `search` with a description of 400 bytes, and `third`
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the notice is `"srv.test" is connected as "srv-test" with 1 tool: "find".`, the line
  `Left out: "search", 1 more` and the line `Every tool asks the owner before it runs.`

#### Scenario: Pipeline: A failure of the server is quoted in the notice
- **GIVEN** a sign-in under way, whose link was given, to `srv.test`, whose sign-in then fails with a text of three
  lines
- **WHEN** the callback comes with its `state` and a code
- **THEN** the notice is `"srv.test" did not sign in: ` followed by that text quoted, one line, each line break the
  two characters `\n` inside the quotes
