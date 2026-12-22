## ADDED Requirements

### Requirement: The end of a sign-in reaches Duq as an input

The end of a sign-in whose link the owner was given — the connection with its tools, a sign-in again, a refusal, a
link no longer good, another failure of the server, Duq's own failure — SHALL be given to the core as one notice
(`input-types`): an input the model answers in the owner's conversation. The core SHALL send the owner no text of
its own about it. A notice the journal cannot keep SHALL be logged with its error, and the sign-in SHALL end as it
did.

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

### Requirement: The authorization server's error reaches the model whole

An error of the authorization server — the `error` and `error_description` of the callback's query, or of the
answer of the token endpoint — SHALL end the sign-in as `connectors.RefusalError` with that code and that description,
neither replaced nor left out, and the notice SHALL be
`<title> did not sign in: the authorization server refused with the error "<code>" and the description
"<description>"`, each in Go's quoted form; without a description, the text ends after the quoted code.

#### Scenario: Pipeline: A code of the callback that RFC 6749 does not name is given as it was sent
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** `GET /oauth/callback` is called with its `state`, `error=invalid_grant` and
  `error_description=Invalid code: this code has already been used`
- **THEN** the notice is `<title> did not sign in: the authorization server refused with the error "invalid_grant"
  and the description "Invalid code: this code has already been used"`

#### Scenario: Pipeline: A refusal of the token endpoint is given with its code and description
- **GIVEN** a sign-in under way whose link was given, to a server whose sign-in ends, once it has the
  authorization, with the `connectors.RefusalError` of the code `invalid_grant` and the description
  `Invalid code: this code has already been used`
- **WHEN** the callback comes with its `state` and a code
- **THEN** the notice is the same text as for that error of the callback

#### Scenario: Pipeline: A refusal without a description ends after its code
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** `GET /oauth/callback` is called with its `state` and `error=access_denied`
- **THEN** the notice is `<title> did not sign in: the authorization server refused with the error "access_denied"`

#### Scenario: Pipeline: A line break in a description stays inside its quotes
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the callback comes with its `state`, `error=x` and a description of two lines
- **THEN** the notice is one line, and the line break is the two characters `\n` inside the quoted description

### Requirement: The reason of a failed sign-in is bounded

The text of a sign-in that failed, which holds what the service sent, SHALL be at most
`DUQ_CONNECTORS_TEXT_LIMIT` bytes: a longer one SHALL be cut at the last whole character within the limit and
followed by `… (cut: the reason was <n> bytes)`, as a call's result is cut (`connector-hardening`). No variable is
added.

#### Scenario: Pipeline: A description longer than the limit is cut and says so
- **GIVEN** the limit 100, and a sign-in under way whose link was given
- **WHEN** the callback comes with its `state`, `error=x` and a description of 300 bytes
- **THEN** the notice is the first 100 bytes of `<title> did not sign in: the authorization server refused …`
  and `… (cut: the reason was <n> bytes)`, where `<n>` is the length of the whole text

## MODIFIED Requirements

### Requirement: Duq signs in to a server that asks for OAuth

When a server answers 401 at its connection and the installation has a public address, Duq SHALL answer
`<title> asks for a sign-in. The owner opens: <URL>`. The URL SHALL be the authorization address of the MCP
authorization specification, for the client `<public address>/oauth/client.json` or one registered dynamically.
After the owner signs in, Duq SHALL finish the connection and give its text as a notice, which the model answers
to the owner in the default channel.

#### Scenario: The owner signs in to a server from the chat
- **GIVEN** the production installation with its public address
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, opens the link Duq
  answers with, and signs in in the browser
- **THEN** the browser shows `Signed in. Return to the chat with Duq.`
- **AND** the owner receives in Telegram one message written by Duq, in the owner's language, that says the server
  is connected and names its tools, and no message that begins with `<title> is connected as`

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
- **AND** the connector is connected with the server's tools, and the notice is the text of the connection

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
owner signs in, the notice SHALL be `<title> is signed in.`.

#### Scenario: Pipeline: A call of a server that signed Duq out gives a link
- **GIVEN** a connected server that answers 401 to a call, with a kept token that cannot be renewed
- **WHEN** one of its tools is called
- **THEN** the result is `<title> asks for a sign-in again. The owner opens: <URL>`, and the connector keeps its
  tools and their states
- **AND** after the callback with an accepted code the notice is `<title> is signed in.`

### Requirement: A sign-in link is good for a bounded time

A sign-in under way SHALL end `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds after it started, and when the core stops.
`GET /oauth/callback` SHALL act on a `state` once and only while its sign-in is under way. The page of a refusal
SHALL repeat nothing the authorization server sent.

#### Scenario: Pipeline: A sign-in nobody finished is told
- **GIVEN** a sign-in under way at a connection
- **WHEN** `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds pass without a callback
- **THEN** the notice is
  `<title> was not signed in to: the sign-in was not finished in time, and its link is no longer good.`
- **AND** the connector is kept, not connected, and `/connectors` shows it with `waits for a sign-in`

#### Scenario: Pipeline: An unknown state is refused
- **WHEN** `GET /oauth/callback` is called with a `state` of no sign-in under way, or a second time with one
- **THEN** the answer is 404 `This sign-in link is no longer good. Ask Duq to connect the server again.`

#### Scenario: Pipeline: A refusal of the service is told
- **GIVEN** a sign-in under way at a connection
- **WHEN** `GET /oauth/callback` is called with its `state` and `error=access_denied`
- **THEN** the answer is 200 `Not signed in. Return to the chat with Duq.`
- **AND** the notice is `<title> did not sign in: the authorization server refused with the error "access_denied"`

### Requirement: A store that fails in a sign-in is told as Duq's failure

When Duq's own store fails in a sign-in whose link the owner was given, the notice SHALL be
`Duq failed while signing in to <title>: <cause>`, and Duq SHALL keep the connector, its tools and its secrets as
they are. When no link was given yet, the failure SHALL be the error of the request that began the sign-in.
Neither SHALL be told as `<title> did not sign in`.

#### Scenario: Pipeline: A store that fails at the end of a sign-in keeps the connector and its grant
- **GIVEN** a sign-in under way at a connection, whose link the owner was given, and a store of connectors that
  fails to keep the tools
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the notice is `Duq failed while signing in to <title>: <cause>`, and the connector is kept, not
  connected, with the secret `oauth/<name>`

#### Scenario: Pipeline: A store that fails before a sign-in's link is the request's error
- **GIVEN** a server that answers 401, and a store of secrets whose reads fail once the sign-in began
- **WHEN** it is connected
- **THEN** the connection returns the store's error, no notice is given, and the connector is still kept

### Requirement: The sign-in of the port connectors.Servers

`Servers.SignIn` SHALL sign in to a server whose `OAuth` has no grant: it gives `fetch` the authorization link and
its `state`, waits for what `fetch` returns, keeps the grant by `OAuth.Grants.Keep`, and returns the tools the
server lists. The session SHALL be bounded by its context alone, not by the time of a call. An error of `fetch`
SHALL end the sign-in with that error. An answer of the token endpoint that names an error SHALL end it with
`connectors.RefusalError` of that code and description. Over `sse` it SHALL return `ErrNoSignIn` before any request.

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

#### Scenario: Pipeline: A token endpoint that names an error ends the sign-in as a refusal
- **GIVEN** a token endpoint that answers 400 with `{"error":"invalid_grant","error_description":"used"}`
- **WHEN** `fetch` returns an authorization
- **THEN** `SignIn` returns an error for which `errors.As` finds a `connectors.RefusalError` with the code
  `invalid_grant` and the description `used`, and no grant is kept

### Requirement: The sign-ins under way are one value of the manager

`manager.SignIns` SHALL hold the sign-ins under way, in memory only, by connector and by `state`: it is built with
the context of the core's run alone, and it alone holds them. The manager SHALL hold the public address, the time
before a link, the time of a sign-in and the function that gives the core a notice, given to `manager.New`.
`SignIns` SHALL offer the public listener `Authorize`, and `Refuse` with the code and the description the
authorization server sent, each acting on a `state` once and reporting whether it was known and nothing else.

#### Scenario: Pipeline: A state is known once and only while its sign-in is under way
- **GIVEN** a sign-in under way whose link has the state `s1`
- **WHEN** `Authorize` is called with `s1` twice, and with `s2`
- **THEN** the first call reports the state known and the sign-in goes on; the other two report it unknown
