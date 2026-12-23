## MODIFIED Requirements

### Requirement: The libraries of connector-sign-in

The authorization of the MCP specification — the server's and the authorization server's metadata, PKCE, the
Client ID Metadata Document, the dynamic registration — SHALL be done by `auth.AuthorizationCodeHandler` of
`github.com/modelcontextprotocol/go-sdk`, and a token and its renewal by `golang.org/x/oauth2`. Written by hand are
only the table of the sign-ins under way, which the SDK leaves to its caller, and the wait at the hub.

#### Scenario: Pipeline: A refused renewal is unauthorized
- **GIVEN** a kept grant whose token has expired, and a token endpoint that answers `invalid_grant`
- **WHEN** the client of the servers calls a tool
- **THEN** the call returns a failure that is `Refused`

#### Scenario: Pipeline: An unreachable token endpoint is not unauthorized
- **GIVEN** a kept grant whose token has expired, and a token endpoint that cannot be reached
- **WHEN** the client of the servers calls a tool
- **THEN** the call returns a failure that is not `Refused` and no error
