## ADDED Requirements

### Requirement: A sign-in writes to the connector its link was kept on

A sign-in SHALL keep its link, its grant, its tools and the end of its link on one connector, the one its link was
kept on, by its identity. A sign-in that finds that connector gone SHALL keep nothing: before its link it SHALL answer
its request `No MCP server is connected as <name>.`, and after its link it SHALL tell nothing.

#### Scenario: Pipeline: A sign-in that ends after its connector was replaced keeps nothing
- **GIVEN** a sign-in under way for the connector `srv` at `https://one.test/mcp`, whose link the owner was given,
  and a store in which `srv` is then removed and a connector `srv` at `https://two.test/mcp` is kept, the wait of
  the sign-in left as it is
- **WHEN** the outcome comes with a code the authorization server accepts
- **THEN** no secret is written, the kept `srv` holds no grant, no tool and no link, and no notice is given

#### Scenario: Pipeline: A sign-in whose connector was removed before its link answers its request
- **GIVEN** a connector `srv` kept and not connected, whose server answers 401
- **WHEN** `srv` is connected again, and removed in the store while its server is asked for its tools, the waits
  left as they are
- **THEN** the answer is `No MCP server is connected as srv.` without an error, no link is kept, and no notice is
  given

### Requirement: A sign-in whose name another address took gives no link

A sign-in of a server that was not kept, whose name a connector at another address holds when its link is to be kept,
SHALL answer its request `<name> is connected at another address: <address>.`, give no link, and keep and tell nothing
more.

#### Scenario: Pipeline: A sign-in whose name another address took gives no link
- **GIVEN** a server at `https://one.test/mcp` that answers 401 and is not kept, named `srv`, and a store that
  keeps a connector `srv` at `https://two.test/mcp` before the link of the sign-in is to be kept
- **WHEN** the server is connected
- **THEN** the answer is `srv is connected at another address: https://two.test/mcp.`, the kept `srv` holds no
  link, no notice is given, and the wait at the return has ended

## MODIFIED Requirements

### Requirement: The port connectors.Grants

`connectors.Grants` SHALL keep the grant of one server, an opaque JSON object. `Keep` keeps the grant given. `Renew`
gives `renew` the grant kept last and keeps what it returns, one renewal at a time; it keeps nothing when `renew`
fails, and with no grant kept it returns `connectors.ErrSignedOut` and calls nothing. An error of the store SHALL stay
in the chain of either error. The manager implements it over the store of secrets, for one connector by its identity.

#### Scenario: Pipeline: A renewal is given the grant kept last and keeps what it returns
- **GIVEN** a connector `srv` whose kept grant is `{"n":1}`
- **WHEN** `Renew` is called with a function that returns `{"n":2}`
- **THEN** the function is given `{"n":1}`, and the secret of the grant of `srv` holds `{"n":2}`

#### Scenario: Pipeline: Two renewals of one server run one at a time
- **GIVEN** a connector `srv` whose kept grant is `{"token":"t1"}`, and a renewal under way that will keep
  `{"token":"t2"}`
- **WHEN** a second renewal of the same server is begun before the first ends
- **THEN** the second is given `{"token":"t2"}`, what the first kept

#### Scenario: Pipeline: A renewal with no grant kept is not found
- **GIVEN** the grants of a kept connector that holds no grant, and the grants in memory of `connectorstest` with
  nothing kept
- **WHEN** `Renew` is called on each
- **THEN** each returns an error that is `connectors.ErrSignedOut`, and the function is not called

### Requirement: What connector-sign-in stores

The capability SHALL keep one secret per signed-in connector, `oauth/<identity>`: the JSON object with `client_id`,
`client_secret`, `token_url`, `auth_style` and `token`, the token of `golang.org/x/oauth2`. It has no table: the link
of the sign-in under way is the column `connectors.sign_in`, empty when there is none. The `state` of the link is read
off it; the PKCE verifier is not stored: a restart ends the sign-in.

#### Scenario: Pipeline: A finished sign-in is one secret under the connector's name
- **GIVEN** a sign-in under way for the connector `srv`
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the store of secrets holds, under `oauth/` and the identity of `srv`, the grant the client of the servers
  gave to be kept, in the form `A kept sign-in keeps its form` of `architecture` fixes, and no other secret is
  written

### Requirement: A store that fails in a sign-in is told as Duq's failure

When Duq's own store fails in a sign-in whose link the owner was given, the notice SHALL be
`Duq failed while signing in to "<title>": <cause>`, and Duq SHALL keep the connector, its tools and its secrets as
they are. When no link was given yet, the failure SHALL be the error of the request that began the sign-in, and a
connector that was not kept SHALL stay not kept. Neither SHALL be told as `<title> did not sign in`.

#### Scenario: Pipeline: A store that fails at the end of a sign-in keeps the connector and its grant
- **GIVEN** a sign-in under way at a connection, whose link the owner was given, and a store of connectors that
  fails to keep the tools
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the notice is `Duq failed while signing in to "<title>": <cause>`, and the connector is kept, not
  connected, with the secret of its grant

#### Scenario: Pipeline: A store that fails before a sign-in's link is the request's error
- **GIVEN** a connector kept and not connected whose server answers 401, and a store of secrets whose reads fail
  once the server was asked
- **WHEN** it is connected
- **THEN** the connection returns the store's error, no notice is given, and the connector is kept as it was
