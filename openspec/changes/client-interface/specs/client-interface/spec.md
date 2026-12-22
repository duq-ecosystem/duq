## ADDED Requirements

### Requirement: Every client works through one interface

The core SHALL serve `ClientService` of `proto/duq/client/v1` on the handler of its hub link, and it SHALL be the
only way a client reaches the core. Each of its methods SHALL call the same action a chat command and a model's
tool call: listing, searching, connecting, giving a key, setting tools' states, refreshing and removing connectors,
showing and switching the engine.

#### Scenario: A client lists what the chat lists
- **GIVEN** the production installation with a connected server
- **WHEN** `ListConnectors` is called at the installation's client origin with the owner's launch data, and the
  owner sends `/connectors`
- **THEN** both name the same servers, tools and states

#### Scenario: Pipeline: A method changes what a command shows
- **GIVEN** a connected server `srv` with the tool `x` in the state `asks`
- **WHEN** `SetTools` is called for `srv`, `x`, `free`
- **THEN** `/connectors` shows `x` as `free`, and the model is given `srv_x` without a card

#### Scenario: Pipeline: A refusal is told as the action tells it
- **WHEN** `RemoveConnector` is called for `nothing`
- **THEN** the error is `failed_precondition` with the text `/connectors remove nothing` is answered with

### Requirement: The three ways of an action cannot differ

A chat command, a model's tool and a method of `ClientService` SHALL hold no logic of their own. The pipeline SHALL
fail when an action has no method, when a method has no action, when the three ways of an action leave the stores
in different states, and when the package of the handlers imports a store or an adapter.

#### Scenario: Pipeline: An action without a method fails the tests
- **GIVEN** the actions of the connectors and of the engine, and the methods of `ClientService`
- **WHEN** the unit tests run
- **THEN** every action is paired with exactly one method and every method with one action

#### Scenario: Pipeline: The three ways leave the same state
- **GIVEN** equal in-memory stores
- **WHEN** each action is run by its command, by its tool and by its method
- **THEN** the stores are equal after each

#### Scenario: Pipeline: The handlers reach no store
- **WHEN** the linter runs
- **THEN** an import of a store or of an adapter in `internal/client` is an error

### Requirement: Only the owner's client is answered

A request to `ClientService` SHALL carry Telegram's launch data in `Authorization: tma <initData>`. The core SHALL
answer it only when the data is signed with the bot's token, is not older than `DUQ_CLIENT_LAUNCH_AGE` seconds and
names the owner's account; otherwise it SHALL answer `unauthenticated` and call no action. The check SHALL be the
installation's: the bot's token SHALL NOT leave it.

#### Scenario: A stranger's client gets nothing
- **GIVEN** the production installation
- **WHEN** `ListConnectors` is called at the installation's client origin from another machine without launch data
- **THEN** the answer is `unauthenticated`

#### Scenario: Pipeline: The launch data decides
- **GIVEN** launch data signed with the bot's token for the owner's account, the same for another account, the
  owner's signed with another token, and the owner's older than `DUQ_CLIENT_LAUNCH_AGE`
- **WHEN** a method is called with each
- **THEN** the first is answered, and the other three are `unauthenticated` with no action called

### Requirement: The installation holds its link to the hub

At its start the core SHALL dial `<DUQ_HUB_URL>/link` as a WebSocket through its transport of the outside, with
`Authorization: Bearer <the key of hub/link>`, and serve HTTP/2 over it: `ClientService` and the client's page. It
SHALL open the link again after each end, after the pause of the node's tunnel, and SHALL listen on no port for
it. A refusal of the key, 401, SHALL stop the core and name the status.

#### Scenario: The client is reached with no port open
- **GIVEN** the production installation, whose machine has no inbound port open to the internet
- **WHEN** the owner opens the client from the chat
- **THEN** the client lists the connected servers

#### Scenario: Pipeline: The link serves the interface over HTTP/2
- **GIVEN** a hub of the test that accepts the WebSocket and speaks HTTP/2 as its client over it
- **WHEN** the core's link dials it, and the hub sends `ListConnectors` with the owner's launch data
- **THEN** the dial carries `Authorization: Bearer <key>`, and the answer is the list of the connectors

#### Scenario: Pipeline: A link that ended is opened again
- **GIVEN** a link held by a hub of the test, on the fake clock
- **WHEN** the hub closes it
- **THEN** the core dials again after the first pause of the node's tunnel

#### Scenario: Pipeline: A key the hub refuses stops the core
- **GIVEN** a hub of the test that answers the dial 401
- **WHEN** the core starts
- **THEN** the start fails, and its error names the hub's status 401

### Requirement: The link id is derived from the installation's key

The core SHALL keep 32 random bytes in the secret `hub/link`, made at its first start when the store holds none.
The link id SHALL be the first 26 characters of the lower-case base32, without padding, of the key's SHA-256, and
the client origin `https://<link id>.<host of DUQ_HUB_URL>`. No table SHALL be kept for it, here or at the hub.

#### Scenario: Pipeline: The id is the key's
- **GIVEN** the key of 32 zero bytes and `DUQ_HUB_URL` equal to `https://duq.example`
- **WHEN** the client origin is made
- **THEN** it is `https://<the first 26 characters of the lower-case base32 of SHA-256 of the key>.duq.example`

#### Scenario: Pipeline: The key is made once
- **GIVEN** a store of secrets without `hub/link`
- **WHEN** the core starts twice
- **THEN** the store holds one `hub/link` of 32 bytes, and both starts make the same client origin

### Requirement: What the core expects of the hub for the client

The core SHALL expect the hub to answer the dial of `/link` with a WebSocket upgrade, 401 for a key that is not 32
bytes and 409 for an id whose link is held; to be the HTTP/2 client over the WebSocket's binary messages; and to
forward every request of the client origin over that link with its method, path, query, headers and body
untouched, keeping nothing of it.

#### Scenario: Pipeline: The launch data reaches the installation untouched
- **GIVEN** a hub of the test that forwards a request of the client origin with `Authorization: tma d`
- **WHEN** the link's handler receives it
- **THEN** its `Authorization` is `tma d`, and its path and body are those the hub was sent

### Requirement: Duq shows the owner where to act in the client

When a connection outside the client stops at a key or begins a sign-in, Duq SHALL send the owner a message with the
button `Open Duq` that opens the client origin at `/#/connectors/<name>`. For a key it SHALL tell the model only
that the owner was shown where to give it.

#### Scenario: Pipeline: The button opens the server in the client
- **GIVEN** the client origin `https://abc.duq.example`
- **WHEN** the model connects the server `srv`, which needs a key
- **THEN** the owner is sent `<title> needs a key: <description>` with the button `Open Duq` that opens
  `https://abc.duq.example/#/connectors/srv`
- **AND** the tool's result is `<title> needs a key. Duq showed the owner where to give it.`

#### Scenario: Pipeline: A sign-in is shown with the button
- **GIVEN** the client origin `https://abc.duq.example` and a server `srv` that answers 401
- **WHEN** the model connects it
- **THEN** the owner is sent `<title> asks for a sign-in.` with the button `Open Duq` that opens
  `https://abc.duq.example/#/connectors/srv`

### Requirement: The configuration of client-interface

The core SHALL read `DUQ_CLIENT_LAUNCH_AGE`, in seconds above zero, the oldest launch data it answers, and
`DUQ_HUB_URL` as `sign-in-return` states it. `DUQ_CLIENT_LAUNCH_AGE` has no default in code: the core SHALL NOT
start without it or with a refused value, and its error SHALL name the variable.

#### Scenario: Pipeline: A wrong age of the launch data stops the core
- **WHEN** the core is started without `DUQ_CLIENT_LAUNCH_AGE`, and with it equal to `0`
- **THEN** each start fails, and its error names the variable
