## Purpose

The hub is the project's site program, `duq-hub`, run by the project at one address for every installation. Its one
function is the return of an OAuth sign-in to an MCP server: Duq's client document, the redirect address the
browser returns to, and the wait from which an installation takes the outcome of its own sign-in.

## ADDED Requirements

### Requirement: The hub serves Duq's client document

`GET /oauth/client.json` SHALL answer 200 with the Client ID Metadata Document of Duq for `DUQ_HUB_URL`, the same for
every installation: `client_id` `<hub>/oauth/client.json`, `client_name` `Duq`, `redirect_uris`
`["<hub>/oauth/callback"]`, `grant_types` `["authorization_code","refresh_token"]`, `response_types` `["code"]`,
`token_endpoint_auth_method` `none`. The hub SHALL serve no route but the three of this capability, and SHALL derive
no address from a request's headers.

#### Scenario: The hub's document is reached from the internet
- **WHEN** `https://<the hub's domain>/oauth/client.json` is requested from a machine outside the hub's network
- **THEN** the answer is 200 over HTTPS, and the document's `client_id` is that address and
  its `redirect_uris` is `["https://<the hub's domain>/oauth/callback"]`

#### Scenario: Pipeline: The hub's document names the client
- **GIVEN** a hub of `DUQ_HUB_URL=https://duq.example`
- **WHEN** `GET /oauth/client.json` is called
- **THEN** the answer is 200 `application/json` with `client_id` `https://duq.example/oauth/client.json`,
  `client_name` `Duq`, `redirect_uris` `["https://duq.example/oauth/callback"]`, `grant_types`
  `["authorization_code","refresh_token"]`, `response_types` `["code"]` and `token_endpoint_auth_method` `none`

#### Scenario: Pipeline: The hub's addresses come from its configuration
- **GIVEN** a hub of `DUQ_HUB_URL=https://duq.example`
- **WHEN** `GET /oauth/client.json` is called with `Host: other.example` and `X-Forwarded-Host: other.example`
- **THEN** the document names `https://duq.example/oauth/client.json` and `https://duq.example/oauth/callback`, and
  nothing of `other.example`

#### Scenario: Pipeline: The hub serves nothing else
- **WHEN** `GET /health`, `GET /nodes/server`, `GET /oauth/outcome` and `POST /oauth/callback` are called
- **THEN** the first two answer 404, and the last two 404 or 405, and no wait is recorded

### Requirement: An installation waits at the hub for its outcome

`POST /oauth/outcome` with the form field `state` SHALL record a wait for that `state`, answer 200
`application/json` with its headers sent at once, and send, when the callback of that `state` comes, one JSON object
of what the callback was sent, then end. An empty `state` SHALL be 400. A request that ends before SHALL forget its
wait.

#### Scenario: Pipeline: A wait receives what the authorization server sent
- **GIVEN** a wait under way for the `state` `s1`, whose headers 200 were sent
- **WHEN** `GET /oauth/callback?code=c1&state=s1&iss=https://as.test` is called
- **THEN** the wait's body is `{"code":"c1","state":"s1","iss":"https://as.test"}` and the wait has ended

#### Scenario: Pipeline: A wait receives the service's error as it was sent
- **GIVEN** a wait under way for the `state` `s1`
- **WHEN** the callback of `s1` comes with `error=invalid_grant` and `error_description=Invalid code: used`
- **THEN** the wait's body is `{"state":"s1","error":"invalid_grant","error_description":"Invalid code: used"}`

#### Scenario: Pipeline: A wait without a state is refused
- **WHEN** `POST /oauth/outcome` is called with no `state`
- **THEN** the answer is 400, and no wait is recorded

#### Scenario: Pipeline: A wait whose request ended is forgotten
- **GIVEN** a wait under way for the `state` `s1`
- **WHEN** its request's context ends, and the callback of `s1` then comes with a code
- **THEN** the callback is answered 404 `This sign-in link is no longer good. Ask Duq to connect the server again.`

### Requirement: The first wait for a state is the only one

A `state` SHALL have at most one wait under way: a second `POST /oauth/outcome` with a `state` already awaited SHALL be
409 and leave the first wait as it is. The hub SHALL hold at most `DUQ_HUB_WAITERS` waits at once and answer 503 to
one more.

#### Scenario: Pipeline: A second wait for a state is refused
- **GIVEN** a wait under way for the `state` `s1`
- **WHEN** `POST /oauth/outcome` is called again with `s1`, and the callback of `s1` then comes with a code
- **THEN** the second answer is 409, and the first wait receives the code

#### Scenario: Pipeline: A wait beyond the bound is refused
- **GIVEN** a hub of `DUQ_HUB_WAITERS=2` with two waits under way
- **WHEN** a third wait is asked for, and one of the two then ends, and a fourth is asked for
- **THEN** the third answer is 503, and the fourth is 200

### Requirement: The browser returns to the hub

`GET /oauth/callback` SHALL, for a `state` awaited, hand the wait the query's `code`, `state`, `iss`, `error` and
`error_description` once and answer 200 `Signed in. Return to the chat with Duq.`, or with an `error`
`Not signed in. Return to the chat with Duq.`; for any other `state` 404
`This sign-in link is no longer good. Ask Duq to connect the server again.` A page SHALL repeat nothing of the query.

#### Scenario: The owner's browser shows the hub's page after a sign-in
- **GIVEN** the production installation, on a machine the internet cannot reach
- **WHEN** the owner opens the link of a sign-in Duq gave and signs in at the service
- **THEN** the browser is at `https://<the hub's domain>/oauth/callback` and shows
  `Signed in. Return to the chat with Duq.`

#### Scenario: Pipeline: The callback answers the browser by what it was sent
- **WHEN** the hub receives the callback of an awaited `state` with a code, that of another awaited `state` with
  `error=x` and `error_description=<script>`, and a callback of a `state` nobody awaits
- **THEN** it answers 200 `Signed in. Return to the chat with Duq.`, 200
  `Not signed in. Return to the chat with Duq.` and 404
  `This sign-in link is no longer good. Ask Duq to connect the server again.`, each `text/plain` with
  `X-Content-Type-Options: nosniff`

#### Scenario: Pipeline: A state is handed over once
- **GIVEN** a wait under way for the `state` `s1`
- **WHEN** the callback of `s1` comes twice
- **THEN** the first is answered 200, the second 404, and the wait received one object

### Requirement: The hub keeps the waits in memory only

The hub SHALL keep a wait under way in its memory only, by the SHA-256 of its `state`, and SHALL keep nothing else:
no database, no file, no outcome after it was handed over. Its log SHALL hold no query, `code` or `state`. On
SIGTERM or SIGINT the hub SHALL close every connection at once and exit with 0; a restart loses every wait.

#### Scenario: Pipeline: The hub's log holds no code and no state
- **GIVEN** a hub that logs to a buffer
- **WHEN** a wait for `s1` is recorded and the callback of `s1` comes with `code=c1`
- **THEN** the buffer holds neither `c1` nor `s1`

#### Scenario: Pipeline: A stopped hub ends the waits under way
- **GIVEN** the hub of the image of the commit on the real Docker Compose, with a wait under way
- **WHEN** `docker compose stop hub` is run
- **THEN** the container exits with 0 at once, and the wait's body ends without an object

### Requirement: The configuration of the hub

The hub SHALL read `DUQ_HUB_URL`, `https://<host>` without a path, its own address; `DUQ_HUB_ADDR`, the `host:port` it
listens on; `DUQ_HUB_WAITERS`, an integer above zero; and `DUQ_HUB_HEADER_TIMEOUT`, seconds above zero, the time a
request may take to send its headers. None has a default in code; a wrong or missing one SHALL stop the hub with
`duq-hub: <variable>: <reason>` and the exit code 1.

#### Scenario: Pipeline: A wrong variable stops the hub
- **WHEN** the hub's function is called without `DUQ_HUB_ADDR`, with `DUQ_HUB_URL=https://duq.example/x`, with
  `DUQ_HUB_URL=http://duq.example`, with `DUQ_HUB_WAITERS=0`, and with `DUQ_HUB_HEADER_TIMEOUT=0`
- **THEN** each call returns 1, and standard error is one line that starts with `duq-hub: ` and names the variable

#### Scenario: Pipeline: A slow request's headers are cut
- **GIVEN** a hub of `DUQ_HUB_HEADER_TIMEOUT=10`
- **WHEN** its server is built
- **THEN** its `ReadHeaderTimeout` is 10 seconds

### Requirement: The hub is built into Duq's image and run by its own stack

The image SHALL hold `/usr/local/bin/duq-hub` beside `duq` and `duq-node`. `deploy/hub/compose.yaml` SHALL run the
service `hub` of that image alone, published on `127.0.0.1:${DUQ_HUB_PORT}`; the site's web server, which the
project's operator runs, forwards `/oauth/` of the site to that port and holds its certificate. `duq-hub` SHALL take
no argument.

#### Scenario: Pipeline: The image runs the hub
- **GIVEN** the stack of `deploy/hub/compose.yaml` with the image of the commit and the variables of
  `deploy/hub/.env.example`, on the real Docker Compose
- **WHEN** `GET /oauth/client.json` is asked of `127.0.0.1:<DUQ_HUB_PORT>`
- **THEN** the answer is 200, the document of `https://duq.example`

#### Scenario: Pipeline: The hub refuses an argument
- **WHEN** `duq-hub extra` is called through the program's function
- **THEN** it returns 1 and standard error is `duq-hub: unexpected argument: extra`

### Requirement: The hub is built of these packages

`internal/hub` SHALL hold the hub's handler, its waits, the wire form of the hub and the core's client of the hub; it
SHALL import the standard library and `internal/connectors`, and be imported only by `cmd/duq` and `cmd/duq-hub`.
`cmd/duq-hub` is the hub's composition root and SHALL import the standard library, `internal/hub` and
`internal/environment`.

#### Scenario: Pipeline: The import rules of the hub hold
- **WHEN** the linter runs over the repository
- **THEN** `internal/hub` and `cmd/duq-hub` each have a strict rule that allows exactly the imports named here, and
  the run is green
