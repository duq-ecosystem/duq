# connector-sign-in Specification

## Purpose

The owner signs in to a connected MCP server that asks for OAuth by one link from the chat. This spec states how
the link is made and answered on the installation's public address, where the sign-in is kept, and what happens
when it ends.

## Requirements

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
- **GIVEN** a server that answers 401 and whose authorization server fails
- **WHEN** it is connected
- **THEN** the text begins with `<title> did not sign in: `, and no connector is kept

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

### Requirement: The sign-in of the port connectors.Servers

`Servers.SignIn` SHALL sign in to a server whose `OAuth` has no grant: it gives `fetch` the link and its `state`,
keeps the grant by `OAuth.Grants.Keep`, and returns the server's tools, bounded by its context alone. An error of
`fetch` SHALL be the sign-in's error, but a `connectors.RefusalError`, which SHALL be the cause of its failure.

#### Scenario: Pipeline: A sign-in is not bounded by the time of a call
- **GIVEN** a client of the servers with the timeout of 30 seconds
- **WHEN** `fetch` returns the authorization after 60 seconds on the test's clock
- **THEN** `SignIn` returns the server's tools

#### Scenario: Pipeline: A fetch that fails ends the sign-in with its error
- **WHEN** `fetch` returns an error
- **THEN** `SignIn` returns no failure and an error for which `errors.Is` finds it, and no grant is kept

#### Scenario: Pipeline: A refusal the fetch returns is the cause of the sign-in's failure
- **WHEN** `fetch` returns the `connectors.RefusalError` of the code `access_denied`
- **THEN** `SignIn` returns no error and a failure whose cause is that `RefusalError`, and no grant is kept

### Requirement: A sign-in of a server that offers none

For a server that offers no sign-in `Servers.SignIn` SHALL return a failure whose cause is `ErrNoSignIn`: over `sse`
before any request, and over `streamable-http` when the registration of Duq is answered 401, 403, 404 or 405.

#### Scenario: Pipeline: A sign-in over SSE is refused before any request
- **WHEN** `SignIn` is called for a server of the transport `sse`
- **THEN** it returns a failure whose cause is `ErrNoSignIn`, whose text is
  `the server offers no sign-in`, and the server is asked nothing

#### Scenario: Pipeline: A server that registers no client offers no sign-in
- **GIVEN** servers without metadata that answer 401 to everything, but the registration of a client: one 401, one 404,
  one 502
- **WHEN** `SignIn` is called for each
- **THEN** `fetch` is asked nothing, and the cause of the failure is `ErrNoSignIn` for the first two and not for the
  third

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
- **THEN** the call returns a failure that is `Refused`

#### Scenario: Pipeline: An unreachable token endpoint is not unauthorized
- **GIVEN** a kept grant whose token has expired, and a token endpoint that cannot be reached
- **WHEN** the client of the servers calls a tool
- **THEN** the call returns a failure that is not `Refused` and no error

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

### Requirement: The end of a sign-in is told as what happened

A sign-in SHALL be told as `its sign-in did not start in time` only when it failed without a link within
`DUQ_CONNECTORS_TIMEOUT`; what Duq keeps after it runs outside its bounds. A sign-in stopped before its link, by the
removal of its connector or by the core's stop, SHALL answer the request that waits for it `<title> did not sign in:
its sign-in was stopped`. A connection that fails SHALL NOT stop a sign-in under way.

#### Scenario: Pipeline: A sign-in that ends well is told as the connection whatever its start took
- **GIVEN** a server that answers 401 and whose sign-in returns its tools without a link, and a store that keeps
  the tools only after `DUQ_CONNECTORS_TIMEOUT` has passed on the test's clock
- **WHEN** it is connected
- **THEN** the text is the text of the connection, and the connector is connected with the server's tools

#### Scenario: Pipeline: A sign-in stopped before its link answers the request that began it
- **GIVEN** a connector kept and not connected, whose server answers 401 and then nothing
- **WHEN** it is connected again, and the connector is removed before `DUQ_CONNECTORS_TIMEOUT` passes
- **THEN** the connection is answered `<title> did not sign in: its sign-in was stopped`, and the owner is told
  nothing else of the sign-in

### Requirement: The end of a sign-in reaches Duq as an input

The end of a sign-in whose link the owner was given SHALL be given to the core as one notice (`input-types`), an
input the model answers in the owner's conversation, and the core SHALL send the owner no text of its own about it.
A notice the journal does not take SHALL end the core with the journal's error, as every other append it refuses
does: the outcome is written before its notice.

#### Scenario: Duq tells its owner in its own words that a service refused the sign-in
- **GIVEN** the production installation with its public address
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, opens the link and
  declines the access on the service's page
- **THEN** the owner receives in Telegram one message written by Duq, in the owner's language, that says the
  service refused the sign-in and why, and no message that begins with `<title> did not sign in`
- **AND** the journal holds an `input.received` of the kind `notice` whose text holds `access_denied`, and the
  message the owner received is the `model.replied` of its turn

#### Scenario: Duq tells its owner that a link nobody used is no longer good
- **GIVEN** the production installation with its public address
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, and does not open
  the link for `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds
- **THEN** the owner receives in Telegram one message written by Duq, in the owner's language, that says the link
  is no longer good, and when the owner then asks Duq for the link again, Duq gives a new one

#### Scenario: Pipeline: The end of a sign-in with a link is given as one notice and sent to nobody
- **GIVEN** a manager whose notices are recorded, and a sign-in under way whose link was given
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** one notice is recorded, the text of the connection, and the manager has no other way to reach the owner

#### Scenario: Pipeline: The request that began a sign-in is answered with the link and nothing later
- **GIVEN** a server that answers 401, and a manager whose notices are recorded
- **WHEN** it is connected through the tool `connectors_connect`, and the sign-in then ends
- **THEN** the result of the tool is `<title> asks for a sign-in. The owner opens: <URL>`, returned before the
  sign-in ended, and the end is the one recorded notice

#### Scenario: Pipeline: A sign-in that ends before its link gives no notice
- **GIVEN** a server that answers 401 and has no resource metadata, and a manager whose notices are recorded
- **WHEN** it is connected
- **THEN** the text of the connection begins with `<title> did not sign in: `, and no notice is recorded

#### Scenario: Pipeline: A notice the journal does not take ends the core
- **GIVEN** a core whose store holds a connector with the link of a sign-in, and whose journal refuses the append of
  a notice with `boom`
- **WHEN** the core is started
- **THEN** it ends with the status 1 and one line of its standard error that holds `boom`

### Requirement: A notice is given past the core's stop

What follows an exchange of a sign-in that succeeded — the write of its outcome and its notice — and the notice of
every other end of a sign-in SHALL run in a context the core's stop does not end, so that a sign-in whose grant was
kept is connected and told even when the core stops meanwhile. A removal of the connector SHALL end the wait of its
sign-in and return once it ended.

#### Scenario: Pipeline: A sign-in that ends as the core stops is still notified
- **GIVEN** a sign-in under way whose link was given, and a function of notices that stops the core when it is called
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the context the notice is given in has not ended

#### Scenario: Pipeline: A sign-in that succeeded as the core stopped is kept and told
- **GIVEN** a sign-in under way whose link was given, to a server whose sign-in, once it has the authorization,
  returns its tools only after the context of the core's run has ended
- **WHEN** the return hands its `state` a code, the core's run ends, and the server's sign-in returns
- **THEN** the notice is the text of the connection, and the store holds the connector connected, with the server's
  tools and no link of a sign-in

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

### Requirement: The authorization server's error reaches the model whole

An error of the authorization server, of the callback's query or of the token endpoint, SHALL end the sign-in as a
failure whose cause is `connectors.RefusalError` with its code and description, neither replaced nor left out, and
the notice SHALL be
`"<title>" did not sign in: the authorization server refused with the error "<code>" and the description
"<description>"`; without a description, the text ends after the quoted code.

#### Scenario: Pipeline: A code of the callback that RFC 6749 does not name is given as it was sent
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** `GET /oauth/callback` is called with its `state`, `error=invalid_grant` and
  `error_description=Invalid code: this code has already been used`
- **THEN** the notice is `"<title>" did not sign in: the authorization server refused with the error
  "invalid_grant" and the description "Invalid code: this code has already been used"`

#### Scenario: Pipeline: A refusal of the token endpoint is given with its code and description
- **GIVEN** a sign-in under way whose link was given, to a server whose sign-in ends, once it has the
  authorization, with a failure whose cause is the `connectors.RefusalError` of the code `invalid_grant` and the
  description `Invalid code: this code has already been used`
- **WHEN** the callback comes with its `state` and a code
- **THEN** the notice is the same text as for that error of the callback

#### Scenario: Pipeline: A refusal without a description ends after its code
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** `GET /oauth/callback` is called with its `state` and `error=access_denied`
- **THEN** the notice is `"<title>" did not sign in: the authorization server refused with the error
  "access_denied"`

#### Scenario: Pipeline: A line break in a description stays inside its quotes
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the callback comes with its `state`, `error=x` and a description of two lines
- **THEN** the notice is one line, and the line break is the two characters `\n` inside the quoted description

#### Scenario: Pipeline: A token endpoint that names an error ends the sign-in as a refusal
- **GIVEN** a token endpoint that answers 400 with `{"error":"invalid_grant","error_description":"used"}`
- **WHEN** `fetch` returns an authorization
- **THEN** `SignIn` returns no error and a failure whose cause is a `connectors.RefusalError` with the code

### Requirement: The reason of a failed sign-in is bounded

The notice of the end of a sign-in, which holds what a server, the registry or an authorization server sent, SHALL
be at most `DUQ_CONNECTORS_TEXT_LIMIT` bytes, whether the sign-in failed or succeeded: a longer one SHALL keep
Duq's own words whole, cut the words that came from outside, the latest first, at a whole character before they are
quoted, so that every quoted frame stays closed, and end with `… (cut: the text was <n> bytes)`, `<n>` the length of
the whole notice. No variable is added.

#### Scenario: Pipeline: A description longer than the limit is cut and says so
- **GIVEN** the limit 150, and a sign-in under way to `srv.test` whose link was given
- **WHEN** the callback comes with its `state`, `error=x` and a description of 150 characters `é`, 300 bytes
- **THEN** the notice is `"srv.test" did not sign in: the authorization server refused with the error "x" and the
  description "ééééééé"… (cut: the text was 402 bytes)`, at most 150 bytes

#### Scenario: Pipeline: The notice of a success is bounded as a refusal is
- **GIVEN** the limit 140, and a sign-in under way to `srv.test` whose link was given, whose server lists the tools
  `alpha`, `bravo`, `charlie`, `delta`, `echo`, `foxtrot` and `golf`
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the notice is `"srv.test" is connected as "srv-test" with 7 tools: "alpha, bra".`, the line
  `Every tool asks the owner before it runs.` and `… (cut: the text was 146 bytes)`, at most 140 bytes

### Requirement: A sign-in link is asked of Duq, not of the conversation

The description of the tool `connectors_connect` SHALL tell the model that a sign-in link is never repeated from the
conversation, and that connecting the server again gives the link that is good now.

#### Scenario: Duq gives a good link after the core was killed
- **GIVEN** the production installation, and a sign-in whose link Duq gave and the owner did not open
- **WHEN** the core's container is killed (`docker kill`) and started again, and the owner asks Duq for the sign-in
  link again
- **THEN** Duq asks to connect the server again and gives a link whose `state` is not the first one's

### Requirement: A kept sign-in is read in one place and holds a token

The client of the servers SHALL read a kept sign-in by one function, where a session is given it and where a renewal
reads the one kept last. A kept sign-in without a token SHALL be the error `the kept sign-in has no token`, Duq's
own: no failure of the server, and the token endpoint is not asked. A kept sign-in whose token has no refresh token
SHALL give its token as it is.

#### Scenario: Pipeline: A session given a kept sign-in without a token ends with Duq's error

- **GIVEN** a server whose `OAuth` holds the grant `{}`
- **WHEN** the client of the servers reads its tools
- **THEN** it returns no failure and an error that holds `the kept sign-in has no token`, and the token endpoint is
  not asked

#### Scenario: Pipeline: A renewal that reads a kept sign-in without a token ends with Duq's error

- **GIVEN** a server whose `OAuth` holds a grant with an expired token, and whose `Grants` keep `{}` last
- **WHEN** the client of the servers reads its tools
- **THEN** it returns no failure and an error that holds `the kept sign-in has no token`, and the token endpoint is
  not asked

#### Scenario: Pipeline: A kept sign-in without a refresh token gives its token

- **GIVEN** a server whose `OAuth` holds a grant with a token the server lets in and no refresh token
- **WHEN** the client of the servers reads its tools
- **THEN** it returns the tools, and the token endpoint is not asked

### Requirement: The wait for a renewal ends with its request

A renewal, or a removal of a sign-in, that waits for the end of another renewal SHALL end with the error of its
context once that context ends, and SHALL then have renewed and deleted nothing.

#### Scenario: Pipeline: A renewal that waits ends with its request
- **GIVEN** a renewal under way that does not end
- **WHEN** a second renewal is begun whose context ends after one second
- **THEN** after one second it returns `context deadline exceeded`, and it was given no grant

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

`manager.SignIns` SHALL hold, by connector, each wait under way in this process with what ends it, and no entry of
a wait that ended: no link, no outcome. A removal SHALL end every wait of its connector; the beginning of a
sign-in SHALL end none. The manager SHALL hold the hub's address, the two times of a sign-in, its return
(`connectors.Return`) and the function of a notice, given to `manager.New`, and SHALL offer `Start`, called once
before the core serves.

#### Scenario: Pipeline: A removed connector ends its wait
- **GIVEN** a sign-in under way for the connector `srv`, waiting at a return in memory for the `state` `s1`
- **WHEN** `srv` is removed
- **THEN** the wait for `s1` has ended, and handing `s1` an authorization reports it unknown

#### Scenario: Pipeline: An ended wait and a removal leave no entry
- **GIVEN** a manager on sign-ins built for the test
- **WHEN** a sign-in of `srv` ends by the server's refusal, and a connector that never signed in is removed
- **THEN** the sign-ins hold no entry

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
wait at the hub ends with it, since the wait is one request in the sign-in's context. A connector whose sign-in
ended without connecting it waits for no sign-in: its link is no longer kept.

#### Scenario: Pipeline: A sign-in nobody finished is told
- **GIVEN** a sign-in under way at a connection
- **WHEN** `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds pass without an outcome
- **THEN** the notice is
  `"<title>" was not signed in to: the sign-in was not finished in time, and its link is no longer good.`
- **AND** the connector is kept, not connected, `/connectors` shows it with `not connected`, and its wait has ended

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

### Requirement: A sign-in that began is kept by the store of connectors

Before it gives a link, the core SHALL keep it in the row of its connector, and SHALL first keep a connector that
was not kept. A write that fails SHALL end the sign-in as the error of the request that began it: no link, no
notice. A request for a sign-in while the store holds a link SHALL be answered with that link; sign-ins begin
beside each other, and the store decides whose stands.

#### Scenario: Pipeline: A sign-in that began is kept when its link is given
- **GIVEN** a server that answers 401 and is not kept, and a hub whose answer to the wait is held back by the test
- **WHEN** the server is connected
- **THEN** no connector is kept while the answer is held, and once the link is given the store holds the connector,
  not connected, with the link of its sign-in

#### Scenario: Pipeline: A store that cannot keep that a sign-in began gives no link
- **GIVEN** a server that answers 401 and is not kept, and a store of connectors whose writes fail
- **WHEN** the server is connected
- **THEN** the connection returns the store's error and no link, no notice is given, no connector is kept, and the
  wait at the return has ended

### Requirement: The outcome of a sign-in is written once

The outcome of a sign-in whose link was given SHALL be written once: the server's tools, the connection and the end
of the sign-in as one change when it connected the server, and the end of the sign-in alone when it signed in to a
connected server again, failed, or was not finished in time. Nothing in the memory of the core SHALL say that a
sign-in began, what its link is or how it ended: the core holds only the open wait and what ends it.

#### Scenario: Pipeline: A sign-in that connected the server is ended with its tools
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the return hands its `state` a code the authorization server accepts
- **THEN** the store holds the connector connected, with the server's tools and no link of a sign-in

#### Scenario: Pipeline: A sign-in that failed after its link is ended alone
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the return hands its `state` the error `access_denied`
- **THEN** the store holds the connector, not connected, without tools and with no link of a sign-in

#### Scenario: Pipeline: A sign-in again is kept on the connected connector
- **GIVEN** a connected server that answers 401 to a call
- **WHEN** one of its tools is called, and the return then hands the `state` of the link a code
- **THEN** after the call the store holds the connector connected, with its tools and their states and the link of
  its sign-in; after the code it holds no link

### Requirement: A sign-in the core's end cut short is ended when the core starts

A sign-in whose link was given and which the core's end cut short, a stop or a kill, SHALL be ended when the core
next starts: for every connector the store holds a link of a sign-in for, the core SHALL keep that there is none and
give the notice
`"<title>" was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good.`.
A core that stops SHALL write and tell nothing of a sign-in under way, and a sign-in stopped before its link SHALL
give no notice.

#### Scenario: Duq tells its owner that a restart ended a sign-in
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, does not open the
  link, and `docker compose restart duq` is run
- **THEN** once the core is healthy the owner receives in Telegram one message written by Duq, in the owner's
  language, that says the link is no longer good
- **AND** when the owner then asks Duq for the link again, Duq gives a link whose `state` is not the first one's, and
  signing in through it connects the server

#### Scenario: Duq tells its owner that a kill ended a sign-in
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, does not open the
  link, and the core's container is killed (`docker kill`) and started again
- **THEN** once the core is healthy the owner receives in Telegram one message written by Duq, in the owner's
  language, that says the link is no longer good, and `/connectors` shows the server with `not connected`

#### Scenario: Pipeline: A sign-in left begun is ended and told when the core starts
- **GIVEN** a store that holds the connector `srv`, titled `Srv`, not connected, with the link of a sign-in, the
  connected connector `old` with one, and the connector `key` with none
- **WHEN** the manager is started
- **THEN** the notices are
  `"Title of old" was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good.`
  and the same for `"Srv"`, and no other
- **AND** the store holds `srv` not connected and `old` connected with its tools, neither with a link, and a second
  start gives no notice

#### Scenario: Pipeline: The core's stop leaves a sign-in begun and tells nothing
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the context of the core's run ends
- **THEN** no notice is given, the wait at the return has ended, and the store holds the connector, not connected,
  with the link of its sign-in

#### Scenario: Pipeline: A sign-in the core's stop ends before its link gives no notice
- **GIVEN** a server that answers 401 and then nothing
- **WHEN** it is connected, and the context of the core's run ends before `DUQ_CONNECTORS_TIMEOUT` passes
- **THEN** the connection is answered `<title> did not sign in: its sign-in was stopped`, no notice is given, and no
  connector is kept

### Requirement: The store decides whose sign-in of a connector stands

The store's write of a link SHALL keep it only when the row holds none. A sign-in whose link was not kept SHALL
answer its request with the link the row holds, end its own exchange, and write, remove and tell nothing more.
Nothing in the core SHALL make a sign-in wait for another: a request SHALL wait for the first answer of its own
sign-in only, until its own context ends.

#### Scenario: Pipeline: A sign-in of one server does not wait for a slow one of another
- **GIVEN** a server `a` that answers 401 and then nothing, and a server `b` that answers 401 and gives its link
- **WHEN** `a` is connected and, while its request waits, `b` is connected
- **THEN** the connection of `b` is answered with the link of `b` while the request of `a` still waits

#### Scenario: Pipeline: A request for a sign-in ends with its context
- **GIVEN** the servers `a` and `b`, which answer 401 and then nothing
- **WHEN** `a` is connected, and `b` is connected in a request whose context ends before `DUQ_CONNECTORS_TIMEOUT`
  has passed on the test's clock
- **THEN** the connection of `b` returns the error of its context when that context ends

#### Scenario: Pipeline: Two sign-ins of one server begun at once give one link
- **GIVEN** a server that answers 401 and is not kept, and a hub whose answers to the waits are held back by the
  test
- **WHEN** the server is connected in two requests, both waits are held at the hub, and the test lets them go
- **THEN** both connections are answered with one URL, the store holds the connector with that link, one wait is
  left at the return, and no notice is given

### Requirement: The start limit of a sign-in bounds what is asked of the server

The time before a link, `DUQ_CONNECTORS_TIMEOUT`, SHALL be stopped when the server gave the link, before the store
is written: no call of the store SHALL run in a context that time can end, and its passing SHALL reach nobody as
`context.Canceled`. A link the server gave after that time had passed SHALL NOT be kept or given: the sign-in ends
as `its sign-in did not start in time`.

#### Scenario: Pipeline: A link given in time is kept and given whatever the store takes
- **GIVEN** a server that answers 401 and gives its link at once, and a store that keeps the link only after
  `DUQ_CONNECTORS_TIMEOUT` has passed on the test's clock, in a request that outlives it
- **WHEN** the server is connected
- **THEN** the context the store was called in had not ended, the text is
  `<title> asks for a sign-in. The owner opens: <URL>`, and the store holds the link

#### Scenario: Pipeline: A link given after the start limit is not kept
- **GIVEN** a server that answers 401 and gives its link only after `DUQ_CONNECTORS_TIMEOUT` has passed on the
  test's clock
- **WHEN** it is connected
- **THEN** the connection is answered `<title> did not sign in: its sign-in did not start in time`, the store was
  not asked to keep a link, and no connector is kept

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

### Requirement: Pre-registered OAuth metadata on curated connectors

`connectors.Connector` SHALL carry optional `OAuth *connectors.OAuthProvider` (`issuer`, `client_id`, `token_url`, `scopes`, `params`), persisted by `connectors.Store` and read from `GET <hub>/catalog/connectors`. Connecting a connector with non-nil `OAuth` and no kept `oauth/<id>` grant SHALL begin OAuth sign-in immediately using `PreregisteredClient`, filtered `scopes`, extra authorization `params`, and `token_url` for token exchange and renewal (`A-5`).

#### Scenario: Pipeline: Store persists pre-registered OAuth provider metadata on connectors
- **GIVEN** a connector with `OAuthProvider` (`issuer`, `client_id`, `token_url`, `scopes`, `params`)
- **WHEN** it is added to `connectors.Store` and read back via `Get` and `List`
- **THEN** both `Get` and `List` return the exact `OAuthProvider` fields without sharing mutable slices or maps
