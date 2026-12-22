## ADDED Requirements

### Requirement: A sign-in returns through the project's hub

Every installation SHALL sign in as the one client of the hub at `DUQ_HUB_URL`, whose redirect address is the hub's
`/oauth/callback`, and SHALL take the outcome of its sign-in from the hub by a request it opens itself. An
installation SHALL need no public address, no open port and no certificate to sign in to a server. The hub is the
project's site, a system outside this repository that the core calls, as it calls Telegram.

#### Scenario: An installation the internet cannot reach signs in to a server
- **GIVEN** the production installation on a machine that has no public address and no open port
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, opens the link and
  signs in at the service
- **THEN** the browser shows the hub's page `Signed in. Return to the chat with Duq.`, and Duq tells the owner in
  Telegram, in the owner's language, that the server is connected and how many tools it has

### Requirement: The link is given once the hub holds its state

Before it gives the owner a link, the core SHALL ask the hub to hold a wait for the link's `state` and SHALL give the
link only after the hub answered 200. It SHALL then take the outcome from that one request, read at most
`DUQ_CONNECTORS_BODY_LIMIT` bytes of it, and end the sign-in with the authorization, or with the service's error as
`connectors.RefusalError`.

#### Scenario: Pipeline: The link waits for the hub
- **GIVEN** a hub whose answer to the wait is held back by the test
- **WHEN** a server that answers 401 is connected
- **THEN** the request of the connection has no link while the answer is held, and receives
  `<title> asks for a sign-in. The owner opens: <URL>` once the hub answered 200, the URL's `state` equal to the
  `state` of the wait

#### Scenario: Pipeline: The outcome of the hub ends the sign-in
- **GIVEN** a sign-in under way whose wait at the hub was answered 200
- **WHEN** the body of the wait is `{"code":"c1","state":"<state>"}`, and in another sign-in
  `{"state":"<state>","error":"access_denied"}`
- **THEN** the first sign-in exchanges `c1`, and the second ends with the notice `"<title>" did not sign in: the
  authorization server refused with the error "access_denied"`

### Requirement: What the core expects of the hub

The core SHALL wait for the outcome of a sign-in by `POST <hub>/oauth/outcome` with the form field `state`
(`application/x-www-form-urlencoded`), through the core's transport of the connectors. It SHALL expect 200 with the
headers sent before the outcome, then one JSON object with `code`, `state` and `iss`, or `error` and
`error_description`, as the authorization server sent them to the callback. Any other status SHALL fail the sign-in.

#### Scenario: Pipeline: The client asks the hub's outcome with the state
- **GIVEN** a client of the hub at `https://duq.example` and a hub that answers 409
- **WHEN** `Await` is called with the `state` `s 1`
- **THEN** the request is `POST https://duq.example/oauth/outcome` of `application/x-www-form-urlencoded` with the
  body `state=s+1`, and `Await` returns an error that carries `connectors.ErrReturn`

#### Scenario: Pipeline: The client takes the outcome once the hub holds the wait
- **GIVEN** a hub that answers 200 at once and writes `{"code":"c1","state":"s1","iss":"https://as.test"}` only
  after the wait is ready
- **WHEN** `Await` is called with `s1`
- **THEN** `ready` is called before the outcome is written, and `Await` returns the authorization of `c1`, `s1` and
  `https://as.test`

### Requirement: The statuses of the hub's refusals

The core SHALL expect the hub to refuse a wait with 400 for an empty `state`, 409 for a `state` already awaited, and
503 when the hub holds no more waits, and SHALL name the status in the failure.

#### Scenario: Pipeline: A refused wait names the status
- **GIVEN** a client of the hub and a hub that answers 503
- **WHEN** `Await` is called
- **THEN** it returns an error that carries `connectors.ErrReturn` and names `503`, and `ready` was not called

### Requirement: A failure of the hub is Duq's failure

When the hub refuses a wait, redirects it, cannot be reached, ends it without an outcome, or answers an outcome of
another `state` or with neither a `code` nor an `error`, the sign-in SHALL end as Duq's failure: with a link given,
the notice `Duq failed while signing in to "<title>": <cause>`, the cause naming the return of the sign-in; before a
link, the error of the request that began it. Nothing SHALL retry or follow the wait.

#### Scenario: Pipeline: A redirect of the hub is not followed
- **GIVEN** a hub that answers the wait 301, 307 or 308 with a `Location`
- **WHEN** `Await` is called
- **THEN** it returns an error that carries `connectors.ErrReturn` and names the status, `ready` was not called, and
  one request was made

#### Scenario: Pipeline: An outcome that is no outcome of the state is Duq's failure
- **GIVEN** a wait for the `state` `s1` answered 200
- **WHEN** its body is `{}`, `null`, `{"state":"s1"}` or `{"code":"c1","state":"s2"}`
- **THEN** `Await` returns an error that carries `connectors.ErrReturn`, and no authorization

#### Scenario: Pipeline: A hub that refuses the wait fails the request
- **GIVEN** a hub that answers the wait 503
- **WHEN** a server that answers 401 is connected
- **THEN** the connection returns an error that names `the return of the sign-in failed` and the status, and no link
  is given

#### Scenario: Pipeline: A wait cut after the link is Duq's failure
- **GIVEN** a sign-in under way whose link was given, and whose wait's body then ends without an object
- **WHEN** the sign-in ends
- **THEN** the notice is `Duq failed while signing in to "<title>": ` followed by a cause that names
  `the return of the sign-in failed`, and the hub was asked once

### Requirement: The sign-ins under way are held by the manager alone

`manager.SignIns` SHALL hold the sign-ins under way, in memory only, by connector: it is built with the context of
the core's run alone, and it alone holds them. The manager SHALL hold the hub's address, the time before a link, the
time of a sign-in, the return of a sign-in (`connectors.Return`) and the function that gives the core a notice, given
to `manager.New`. No table of states SHALL be kept in the core.

#### Scenario: Pipeline: A removed connector ends its wait
- **GIVEN** a sign-in under way for the connector `srv`, waiting at a return in memory for the `state` `s1`
- **WHEN** `srv` is removed
- **THEN** the wait for `s1` has ended, and handing `s1` an authorization reports it unknown

### Requirement: The port connectors.Return

`connectors.Return` SHALL have one method, `Await(ctx, state, ready)`: it holds a wait for `state` where the browser
returns, calls `ready` once the wait is held, and returns what the authorization server sent, as an `Authorization`
or a `RefusalError`. Its own failures SHALL carry `connectors.ErrReturn`; the end of `ctx` SHALL return the context's
error.

#### Scenario: Pipeline: A wait ended by its context returns the context's error
- **GIVEN** a client of the hub whose wait was answered 200
- **WHEN** the context of `Await` ends before the body
- **THEN** `Await` returns the context's error, for which `errors.Is` does not find `connectors.ErrReturn`

#### Scenario: Pipeline: An outcome longer than the bound is a failure of the return
- **GIVEN** `DUQ_CONNECTORS_BODY_LIMIT=64` and a wait whose body is an object of 100 bytes
- **WHEN** `Await` reads it
- **THEN** it returns an error that carries `connectors.ErrReturn`, and `ready` was called once

### Requirement: A sign-in and its wait end in a bounded time

A sign-in under way SHALL end `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds after it started, and when the core stops; its
wait at the hub ends with it, since the wait is one request in the sign-in's context.

#### Scenario: Pipeline: A sign-in nobody finished is told
- **GIVEN** a sign-in under way at a connection
- **WHEN** `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds pass without an outcome
- **THEN** the notice is
  `"<title>" was not signed in to: the sign-in was not finished in time, and its link is no longer good.`
- **AND** the connector is kept, not connected, `/connectors` shows it with `waits for a sign-in`, and its wait has
  ended

#### Scenario: Pipeline: A refusal of the service is told
- **GIVEN** a sign-in under way at a connection, waiting at a return in memory
- **WHEN** the return hands its `state` the error `access_denied`
- **THEN** the notice is `"<title>" did not sign in: the authorization server refused with the error
  "access_denied"`

### Requirement: The client of the hub is one package

`internal/connectors/hub` SHALL be the one place of the wire form of a wait at the hub; it SHALL import the standard
library and `internal/connectors`, and only `cmd/duq` SHALL import it.

#### Scenario: Pipeline: The import rule of the client of the hub holds
- **WHEN** `golangci-lint run` checks the repository
- **THEN** `internal/connectors/hub` has a strict rule that allows the standard library and `internal/connectors`
  only, and the run is green

## MODIFIED Requirements

### Requirement: Duq signs in to a server that asks for OAuth

When a server answers 401 at its connection, Duq SHALL answer `<title> asks for a sign-in. The owner opens: <URL>`.
The URL SHALL be the authorization address of the MCP authorization specification, for the client
`<hub>/oauth/client.json` or one registered dynamically, `<hub>` being `DUQ_HUB_URL`. After the owner signs in, Duq
SHALL finish the connection and give its text as a notice, which the model answers to the owner in the default
channel.

#### Scenario: The owner signs in to a server from the chat
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, opens the link Duq
  answers with, and signs in in the browser
- **THEN** the browser shows `Signed in. Return to the chat with Duq.`
- **AND** the owner receives in Telegram one message written by Duq, in the owner's language, that says that the
  server is connected and how many tools it has, and no message that begins with `<title> is connected as`

#### Scenario: A tool of a signed-in server answers
- **GIVEN** a server the owner signed in to
- **WHEN** the owner asks Duq something that server's tool answers, and approves the card
- **THEN** the answer holds what the server returned

#### Scenario: Pipeline: The link carries what the specification asks
- **GIVEN** a server that answers 401 with its resource metadata, an authorization server that supports Client
  ID Metadata Documents, and `DUQ_HUB_URL=https://duq.example`
- **WHEN** the server is connected
- **THEN** the text is `<title> asks for a sign-in. The owner opens: <URL>`, and the URL has `client_id` equal to
  `https://duq.example/oauth/client.json`, `redirect_uri` equal to `https://duq.example/oauth/callback`,
  `code_challenge_method` `S256`, `resource` equal to the server's address, and a `state`

#### Scenario: Pipeline: The callback finishes the connection
- **GIVEN** a sign-in under way, waiting at a return in memory
- **WHEN** the return hands its `state` a code the authorization server accepts
- **THEN** the connector is connected with the server's tools, and the notice is the text of the connection

#### Scenario: Pipeline: A server without a Client ID Metadata Document registers Duq
- **GIVEN** an authorization server that supports dynamic registration only, and `DUQ_HUB_URL=https://duq.example`
- **WHEN** the server is connected
- **THEN** the authorization server receives a registration with `client_name` `Duq` and the redirect address
  `https://duq.example/oauth/callback`, and the URL carries the `client_id` it returned

#### Scenario: Pipeline: A second request gets the same link
- **GIVEN** a sign-in under way for the connector `srv`
- **WHEN** `srv` is connected again
- **THEN** the text carries the same URL, and neither the authorization server nor the return is asked anything

#### Scenario: Pipeline: A server that cannot be signed in to says why
- **GIVEN** a server that answers 401 and has no resource metadata
- **WHEN** it is connected
- **THEN** the text begins with `<title> did not sign in: `, and no connector is kept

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
- **GIVEN** a connector with the secret `oauth/<name>`, and `DUQ_HUB_URL=https://duq.example`
- **WHEN** one of its tools is called
- **THEN** the server is called once, with the kept sign-in and the client `https://duq.example/oauth/client.json`

#### Scenario: Pipeline: A renewed token is kept
- **GIVEN** a connector whose kept token has expired and has a refresh token
- **WHEN** one of its tools is called
- **THEN** the authorization server is asked for a new token, the call carries it, and the secret holds it

#### Scenario: Pipeline: Removing the connector deletes its sign-in
- **WHEN** a connector with the secret `oauth/<name>` is removed
- **THEN** the store of secrets has no `oauth/<name>`

### Requirement: connector-sign-in is built of these packages

The capability SHALL be built of `internal/connectors` (the ports `Grants` and `Return`, the values of a sign-in, the
two paths and `ClientDocument`), `internal/connectors/manager` (`signin.go`: the sign-ins under way; `vault.go`: the
grant as a secret), `internal/connectors/mcp` (`oauth.go`: the SDK's handler, the form of a grant, its renewal) and
`internal/connectors/hub` (the core's client of the hub). Only `internal/connectors/mcp` SHALL import
`golang.org/x/oauth2` and the SDK's `auth`.

#### Scenario: Pipeline: The import rules of the sign-in hold
- **WHEN** `golangci-lint run` checks the repository
- **THEN** `depguard` reports nothing: `golang.org/x/oauth2` and `github.com/modelcontextprotocol/go-sdk` are on
  the strict list of `internal/connectors/mcp` and on that of no other package of the connectors

### Requirement: The configuration of connector-sign-in

The core SHALL read `DUQ_HUB_URL`, the hub's address, refused when it is not `https://<host>` without a path; and
`DUQ_CONNECTORS_SIGNIN_TIMEOUT`, an integer of seconds, refused when it is not above zero. The time before a link is
`DUQ_CONNECTORS_TIMEOUT` and the bound of an outcome `DUQ_CONNECTORS_BODY_LIMIT`, both of `connector-hardening`.
None has a default in code. The core SHALL read no `DUQ_PUBLIC_URL` and no `DUQ_PUBLIC_ADDR`.

#### Scenario: Pipeline: A wrong variable of the sign-in stops the core
- **WHEN** the core is started without `DUQ_HUB_URL`, with `DUQ_HUB_URL` equal to `https://duq.example/x` and to
  `http://duq.example`, and with `DUQ_CONNECTORS_SIGNIN_TIMEOUT` equal to `0`
- **THEN** each start fails, and its error names the variable

### Requirement: The libraries of connector-sign-in

The authorization of the MCP specification — the server's and the authorization server's metadata, PKCE, the
Client ID Metadata Document, the dynamic registration — SHALL be done by `auth.AuthorizationCodeHandler` of
`github.com/modelcontextprotocol/go-sdk`, and a token and its renewal by `golang.org/x/oauth2`. Written by hand are
only the table of the sign-ins under way, which the SDK leaves to its caller, and the wait at the hub.

#### Scenario: Pipeline: A refused renewal is unauthorized
- **GIVEN** a kept grant whose token has expired, and a token endpoint that answers `invalid_grant`
- **WHEN** the client of the servers calls a tool
- **THEN** the call returns `ErrUnauthorized`

#### Scenario: Pipeline: An unreachable token endpoint is not unauthorized
- **GIVEN** a kept grant whose token has expired, and a token endpoint that cannot be reached
- **WHEN** the client of the servers calls a tool
- **THEN** the call returns an error that is not `ErrUnauthorized`

## REMOVED Requirements

### Requirement: The core serves the public address on a port of its own

**Reason**: The core has no public listener; the client document and the callback are the project's hub's, outside
this repository.
**Migration**: `GET /oauth/client.json` and `GET /oauth/callback` are served by the hub at `DUQ_HUB_URL`;
`DUQ_PUBLIC_ADDR` and `DUQ_PUBLIC_URL` are deleted.

### Requirement: Without a public address a sign-in is not started

**Reason**: Every installation signs in through the hub; there is no installation without an address.
**Migration**: None; a server that answers 401 always begins a sign-in.

### Requirement: A sign-in link is good for a bounded time

**Reason**: The callback that acts on a `state` once is the hub's, outside this repository; what remains of the
installation is the end of a sign-in and of its wait.
**Migration**: `A sign-in and its wait end in a bounded time`.

### Requirement: The sign-ins under way are one value of the manager

**Reason**: The sign-ins keep no table of states and offer no `Authorize` and `Refuse`: the outcome reaches a sign-in
through `connectors.Return`.
**Migration**: `The sign-ins under way are held by the manager alone`; the tests hand an outcome to the return in
memory of `connectorstest`.
