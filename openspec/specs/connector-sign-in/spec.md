# connector-sign-in Specification

## Purpose

The owner signs in to a connected MCP server that asks for OAuth by one link from the chat. This spec states how
the link is made and answered on the installation's public address, where the sign-in is kept, and what happens
when it ends.

## Requirements

### Requirement: Duq signs in to a server that asks for OAuth

When a server answers 401 at its connection and the installation has a public address, Duq SHALL answer
`<title> asks for a sign-in. The owner opens: <URL>`. The URL SHALL be the authorization address of the MCP
authorization specification, for the client `<public address>/oauth/client.json` or one registered dynamically.
After the owner signs in, Duq SHALL finish the connection and tell the owner its text in the default channel.

#### Scenario: The owner signs in to a server from the chat
- **GIVEN** the production installation with its public address
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, opens the link Duq
  answers with, and signs in in the browser
- **THEN** the browser shows `Signed in. Return to the chat with Duq.`
- **AND** Duq tells the owner in Telegram that the server is connected and names its tools

#### Scenario: A tool of a signed-in server answers
- **GIVEN** a server the owner signed in to
- **WHEN** the owner asks Duq something that server's tool answers, and approves the card
- **THEN** the answer holds what the server returned

#### Scenario: Pipeline: The link carries what the specification asks
- **GIVEN** a server that answers 401 with its resource metadata, and an authorization server that supports Client
  ID Metadata Documents
- **WHEN** the server is connected
- **THEN** the text is `<title> asks for a sign-in. The owner opens: <URL>`, and the URL has `client_id` equal to
  `<public address>/oauth/client.json`, `redirect_uri` equal to `<public address>/oauth/callback`,
  `code_challenge_method` `S256`, `resource` equal to the server's address, and a `state`

#### Scenario: Pipeline: The callback finishes the connection
- **GIVEN** a sign-in under way
- **WHEN** `GET /oauth/callback` is called with its `state` and a code the authorization server accepts
- **THEN** the answer is 200 `Signed in. Return to the chat with Duq.`
- **AND** the connector is connected with the server's tools, and the owner is sent the text of the connection

#### Scenario: Pipeline: A server without a Client ID Metadata Document registers Duq
- **GIVEN** an authorization server that supports dynamic registration only
- **WHEN** the server is connected
- **THEN** the authorization server receives a registration with `client_name` `Duq` and the redirect address
  `<public address>/oauth/callback`, and the URL carries the `client_id` it returned

#### Scenario: Pipeline: A second request gets the same link
- **GIVEN** a sign-in under way for the connector `srv`
- **WHEN** `srv` is connected again
- **THEN** the text carries the same URL, and the authorization server is asked nothing

#### Scenario: Pipeline: A server that cannot be signed in to says why
- **GIVEN** a server that answers 401 and has no resource metadata
- **WHEN** it is connected
- **THEN** the text begins with `<title> did not sign in: `, and no connector is kept

### Requirement: A sign-in that ended is asked for again

When a connected server answers 401 to a call, the result of the call SHALL be
`<title> asks for a sign-in again. The owner opens: <URL>`, and the connector and its tools SHALL stay. After the
owner signs in, Duq SHALL tell the owner `<title> is signed in.`.

#### Scenario: Pipeline: A call of a server that signed Duq out gives a link
- **GIVEN** a connected server that answers 401 to a call, with a kept token that cannot be renewed
- **WHEN** one of its tools is called
- **THEN** the result is `<title> asks for a sign-in again. The owner opens: <URL>`, and the connector keeps its
  tools and their states
- **AND** after the callback with an accepted code the owner is sent `<title> is signed in.`

### Requirement: A sign-in link is good for a bounded time

A sign-in under way SHALL end `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds after it started, and when the core stops.
`GET /oauth/callback` SHALL act on a `state` once and only while its sign-in is under way.

#### Scenario: Pipeline: A sign-in nobody finished is told
- **GIVEN** a sign-in under way at a connection
- **WHEN** `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds pass without a callback
- **THEN** the owner is sent
  `<title> was not signed in to: the link is no longer good. Ask Duq to connect it again.`
- **AND** the connector is kept, not connected, and `/connectors` shows it with `waits for a sign-in`

#### Scenario: Pipeline: An unknown state is refused
- **WHEN** `GET /oauth/callback` is called with a `state` of no sign-in under way, or a second time with one
- **THEN** the answer is 404 `This sign-in link is no longer good. Ask Duq to connect the server again.`

#### Scenario: Pipeline: A refusal of the service is told
- **GIVEN** a sign-in under way at a connection
- **WHEN** `GET /oauth/callback` is called with its `state` and `error=access_denied`
- **THEN** the answer is 200 `Not signed in: the service refused: access_denied. Return to the chat with Duq.`
- **AND** the owner is sent `<title> did not sign in: the service refused: access_denied`

### Requirement: The core serves the public address on a port of its own

The core SHALL listen on `DUQ_PUBLIC_ADDR` and serve there exactly `GET /oauth/client.json` and
`GET /oauth/callback`. `/oauth/client.json` SHALL be the Client ID Metadata Document of Duq for `DUQ_PUBLIC_URL`.
The core SHALL NOT start with a `DUQ_PUBLIC_URL` that is neither empty nor `https://<host>` without a path.

#### Scenario: The public address answers
- **WHEN** `https://<the production domain>/oauth/client.json` is requested from another machine
- **THEN** the answer is a JSON document whose `client_id` is that address and whose `redirect_uris` is
  `https://<the production domain>/oauth/callback`

#### Scenario: Pipeline: The document names the client
- **GIVEN** `DUQ_PUBLIC_URL` equal to `https://duq.example`
- **WHEN** `GET /oauth/client.json` is called on the public listener
- **THEN** the document has `client_id` `https://duq.example/oauth/client.json`, `client_name` `Duq`,
  `redirect_uris` `["https://duq.example/oauth/callback"]`, `grant_types` `["authorization_code","refresh_token"]`,
  `response_types` `["code"]` and `token_endpoint_auth_method` `none`

#### Scenario: Pipeline: The public listener serves nothing else
- **WHEN** `GET /health` and `GET /nodes/server` are called on the public listener
- **THEN** each answer is 404

#### Scenario: Pipeline: A public address with a path stops the core
- **WHEN** the core is started with `DUQ_PUBLIC_URL` equal to `https://duq.example/x`, and with `http://duq.example`
- **THEN** each start fails and names `DUQ_PUBLIC_URL`

### Requirement: Without a public address a sign-in is not started

With `DUQ_PUBLIC_URL` empty, a server that answers 401 SHALL be answered
`<title> asks for a sign-in. Duq needs a public address for it: run the install command again and give one.`, and
`GET /oauth/client.json` SHALL answer 404.

#### Scenario: Pipeline: An installation without a public address says what it needs
- **GIVEN** `DUQ_PUBLIC_URL` empty and a server that answers 401
- **WHEN** it is connected
- **THEN** the text is
  `<title> asks for a sign-in. Duq needs a public address for it: run the install command again and give one.`, no
  connector is kept, and the server's metadata is not asked for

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
- **GIVEN** the secret `oauth/srv` holding the grant `{"n":1}`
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
- **GIVEN** a client of the servers with the timeout of 30 seconds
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
- **GIVEN** a sign-in under way whose link has the state `s1`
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
