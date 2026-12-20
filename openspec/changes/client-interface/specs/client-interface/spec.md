## ADDED Requirements

### Requirement: Every client works through one interface

The core SHALL serve `ClientService` of `proto/duq/client/v1` on its public address, and it SHALL be the only way a
client reaches the core. Each of its methods SHALL call the same action a chat command and a model's tool call:
listing, searching, connecting, giving a key, setting tools' states, refreshing and removing connectors, showing
and switching the engine.

#### Scenario: A client lists what the chat lists
- **GIVEN** the production installation with a connected server
- **WHEN** `ListConnectors` is called with the owner's launch data, and the owner sends `/connectors`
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
names the owner's account; otherwise it SHALL answer `unauthenticated` and call no action.

#### Scenario: A stranger's client gets nothing
- **GIVEN** the production installation
- **WHEN** `ListConnectors` is called from another machine without launch data
- **THEN** the answer is `unauthenticated`

#### Scenario: Pipeline: The launch data decides
- **GIVEN** launch data signed with the bot's token for the owner's account, the same for another account, the
  owner's signed with another token, and the owner's older than `DUQ_CLIENT_LAUNCH_AGE`
- **WHEN** a method is called with each
- **THEN** the first is answered, and the other three are `unauthenticated` with no action called

### Requirement: Duq shows the owner where to act in the client

When a connection outside the client stops at a key or begins a sign-in, Duq SHALL send the owner a message with a
button that opens the client at that server, and SHALL tell the model only that the owner was shown where to act.

#### Scenario: Pipeline: The button opens the server in the client
- **GIVEN** the public address `https://duq.example`
- **WHEN** the model connects the server `srv`, which needs a key
- **THEN** the owner is sent `<title> needs a key: <description>` with the button `Open Duq` that opens
  `https://duq.example/#/connectors/srv`
- **AND** the tool's result is `<title> needs a key. Duq showed the owner where to give it.`
