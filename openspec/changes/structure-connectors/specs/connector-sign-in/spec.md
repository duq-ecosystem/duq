## REMOVED Requirements

### Requirement: The sign-in is kept in the store of secrets

**Reason**: Its scenario `The token goes with every call and nowhere else` demands a test of the half it cannot
show: that neither the journal nor the table `connectors` holds the token, values the token cannot reach by
construction. The requirement also does not state the form of what is kept.

**Migration**: Replaced by `A sign-in is kept as one secret`, which keeps the other three scenarios, restates that
one as `The kept sign-in goes with every call`, and states the form of the secret.

## ADDED Requirements

### Requirement: A sign-in is kept as one secret

The client Duq is known as, its token endpoint, the token and the refresh token of a sign-in SHALL be kept as the
secret `oauth/<name>` and nowhere else. Every session of the server SHALL be given the kept sign-in and carry its
token; a token the authorization server renewed SHALL replace the kept one. Removing the connector SHALL delete
the secret.

#### Scenario: A sign-in survives a restart
- **GIVEN** a server the owner signed in to on production
- **WHEN** the core is restarted and the owner asks Duq something that server's tool answers
- **THEN** the tool answers, and the owner is asked for no sign-in

#### Scenario: Pipeline: The kept sign-in goes with every call
- **GIVEN** a connector with the secret `oauth/<name>`
- **WHEN** one of its tools is called
- **THEN** the server is called once, with the kept sign-in and the client `<public address>/oauth/client.json`

#### Scenario: Pipeline: A renewed token is kept
- **GIVEN** a connector whose kept token has expired and has a refresh token
- **WHEN** one of its tools is called
- **THEN** the authorization server is asked for a new token, the call carries it, and the secret holds it

#### Scenario: Pipeline: Removing the connector deletes its sign-in
- **WHEN** a connector with the secret `oauth/<name>` is removed
- **THEN** the store of secrets has no `oauth/<name>`

### Requirement: connector-sign-in is built of these packages

The capability SHALL be built of `internal/connectors` (the port `Grants`, the values of a sign-in, the two
paths and `ClientDocument`), `internal/connectors/manager` (`signin.go`: the sign-ins under way; `vault.go`: the
grant as a secret), `internal/connectors/mcp` (`oauth.go`: the SDK's handler, the form of a grant, its renewal)
and `internal/api` (the two public routes). Only `internal/connectors/mcp` SHALL import `golang.org/x/oauth2` and
the SDK's `auth`.

#### Scenario: Pipeline: The import rules of the sign-in hold
- **WHEN** `golangci-lint run` checks the repository
- **THEN** `depguard` reports nothing: `golang.org/x/oauth2` and `github.com/modelcontextprotocol/go-sdk` are on
  the strict list of `internal/connectors/mcp` and on that of no other package of the connectors

### Requirement: The port connectors.Grants

`connectors.Grants` SHALL keep the grant of one server, an opaque JSON object, by two methods. `Keep` keeps the
grant the authorization server gave. `Renew` gives `renew` the grant kept last and keeps what it returns when it
differs, one renewal of the server at a time; it returns the error of `renew` and keeps nothing then. The manager
implements it over the store of secrets; the client of the servers alone reads the object.

#### Scenario: Pipeline: A renewal is given the grant kept last and keeps what it returns
- **GIVEN** the port
  ```go
  type Grants interface {
      Keep(ctx context.Context, grant json.RawMessage) error
      Renew(ctx context.Context, renew func(kept json.RawMessage) (json.RawMessage, error)) error
  }
  ```
  and the secret `oauth/srv` holding the grant `{"n":1}`
- **WHEN** `Renew` is called with a function that returns `{"n":2}`, and again with one that returns what it is given
- **THEN** the first function is given `{"n":1}` and the secret holds `{"n":2}`, and the second writes nothing

#### Scenario: Pipeline: Two renewals of one server run one at a time
- **GIVEN** the secret `oauth/srv` holding `{"token":"t1"}`, and a renewal under way that will keep `{"token":"t2"}`
- **WHEN** a second renewal of the same server is begun before the first ends
- **THEN** the second is given `{"token":"t2"}`, what the first kept

### Requirement: The sign-in of the port connectors.Servers

`Servers.SignIn` SHALL sign in to a server whose `OAuth` has no grant: it gives `fetch` the authorization link and
its `state`, waits for what `fetch` returns, keeps the grant by `OAuth.Grants.Keep`, and returns the tools the
server lists. The session SHALL be bounded by its context alone, not by the time of a call. An error of `fetch`
SHALL end the sign-in with that error. Over `sse` it SHALL return `ErrNoSignIn` before any request.

#### Scenario: Pipeline: A sign-in is not bounded by the time of a call
- **GIVEN** the signatures
  ```go
  SignIn(ctx context.Context, s Server, fetch Fetch) ([]Definition, error)
  type Fetch func(ctx context.Context, link, state string) (Authorization, error)
  type Authorization struct{ Code, State, Iss string }
  ```
  and a client of the servers with the timeout of 30 seconds
- **WHEN** `fetch` returns the authorization after 60 seconds on the test's clock
- **THEN** `SignIn` returns the server's tools

#### Scenario: Pipeline: A fetch that fails ends the sign-in with its error
- **WHEN** `fetch` returns an error
- **THEN** `SignIn` returns an error for which `errors.Is` finds it, and no grant is kept

#### Scenario: Pipeline: A sign-in over SSE is refused before any request
- **WHEN** `SignIn` is called for a server of the transport `sse`
- **THEN** it returns `ErrNoSignIn`, whose text is `the transport of the server is not one Duq signs in over`, and
  the server is asked nothing

### Requirement: The sign-ins under way are one value of the manager

`manager.SignIns` SHALL hold the sign-ins under way, in memory only, by connector and by `state`: it is built with
the context of the core's run alone, and it alone holds them. The manager SHALL hold the public address, the time
before a link, the time of a sign-in and the function that tells the owner, given to `manager.New`. `SignIns` SHALL
offer the public listener `Authorize` and `Refuse`, each acting on a `state` once and reporting whether it was known.

#### Scenario: Pipeline: A state is known once and only while its sign-in is under way
- **GIVEN** the functions
  ```go
  func NewSignIns(run context.Context) *SignIns
  func (s *SignIns) Authorize(state string, a connectors.Authorization) bool
  func (s *SignIns) Refuse(state, code string) (reason string, known bool)
  ```
  and a sign-in under way whose link has the state `s1`
- **WHEN** `Authorize` is called with `s1` twice, and with `s2`
- **THEN** the first call reports the state known and the sign-in goes on; the other two report it unknown

### Requirement: What connector-sign-in stores

The capability SHALL keep one secret per signed-in connector, `oauth/<name>`: the JSON object with `client_id`,
`client_secret`, `token_url`, `auth_style` and `token`, the token of `golang.org/x/oauth2` with its
`access_token`, `token_type`, `refresh_token` and `expiry`. It has no table. A sign-in under way is not stored: a
restart ends it, and its link is then no longer good.

#### Scenario: Pipeline: A finished sign-in is one secret under the connector's name
- **GIVEN** a sign-in under way for the connector `srv`
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the store of secrets holds `oauth/srv`, the grant the client of the servers gave to be kept, in the form
  `A kept sign-in keeps its form` of `architecture` fixes, and no other secret is written

### Requirement: The configuration of connector-sign-in

The core SHALL read `DUQ_PUBLIC_URL`, a text that may be empty, refused when it is neither empty nor
`https://<host>` without a path; `DUQ_PUBLIC_ADDR`, the address of the public listener, refused when empty; and
`DUQ_CONNECTORS_SIGNIN_TIMEOUT`, an integer of seconds, refused when it is not above zero. The time before a link
is `DUQ_CONNECTORS_TIMEOUT` of `connector-hardening`. None has a default in code.

#### Scenario: Pipeline: A wrong variable of the sign-in stops the core
- **WHEN** the core is started without `DUQ_PUBLIC_URL`, without `DUQ_PUBLIC_ADDR`, and with
  `DUQ_CONNECTORS_SIGNIN_TIMEOUT` equal to `0`
- **THEN** each start fails, and its error names the variable

### Requirement: The libraries of connector-sign-in

The authorization of the MCP specification — the server's and the authorization server's metadata, PKCE, the
Client ID Metadata Document, the dynamic registration — SHALL be done by `auth.AuthorizationCodeHandler` of
`github.com/modelcontextprotocol/go-sdk`, and a token and its renewal by `golang.org/x/oauth2`. Written by hand is
only the table of the sign-ins under way, which the SDK leaves to its caller.

#### Scenario: Pipeline: A refused renewal is unauthorized
- **GIVEN** a kept grant whose token has expired, and a token endpoint that answers `invalid_grant`
- **WHEN** the client of the servers calls a tool
- **THEN** the call returns `ErrUnauthorized`

#### Scenario: Pipeline: An unreachable token endpoint is not unauthorized
- **GIVEN** a kept grant whose token has expired, and a token endpoint that cannot be reached
- **WHEN** the client of the servers calls a tool
- **THEN** the call returns an error that is not `ErrUnauthorized`

### Requirement: The budget of connector-sign-in

The working code of the capability, lines that are neither blank nor comments, SHALL be at most:
`internal/connectors/manager/signin.go` 214 and `internal/connectors/mcp/oauth.go` 128; 342 in all. Its values in
`internal/connectors` and its lines of `vault.go` are counted in `external-connectors`. Its tests SHALL be at most:
the manager's `signin_test.go` 246 and the client's `signin_test.go` 280; 526 in all.

#### Scenario: A change of the sign-in stays within the budget
- **WHEN** a pull request that changes one of these files is read before it is merged
- **THEN** its description gives the lines of working code and of tests of the file before and after, and neither
  is above its number
