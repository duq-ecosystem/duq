# client-interface Specification

## Purpose

The `client-interface` capability exposes `ClientService` (`proto/duq/client/v1`) directly from the core over HTTPS (with Let's Encrypt TLS-ALPN-01 certificates for both IP origins and domain names) as the single authenticated interface for Duq clients, delegating to the same domain actions used by chat commands and model tools.

## Requirements

### Requirement: Every client works through one interface

The core SHALL serve `ClientService` of `proto/duq/client/v1` on its HTTPS client listener, and it SHALL be the
only way a client reaches the core. Each of its methods SHALL call the same action a chat command and a model's
tool call: listing, searching, connecting, giving a key, setting tools' states, refreshing and removing connectors,
showing and switching the engine.

#### Scenario: A client lists what the chat lists
- **GIVEN** the production installation with a connected server
- **WHEN** `ListConnectors` is called at `DUQ_CLIENT_ORIGIN` with the owner's launch data, and the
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
- **WHEN** `ListConnectors` is called at `DUQ_CLIENT_ORIGIN` from another machine without launch data
- **THEN** the answer is `unauthenticated`

#### Scenario: Pipeline: The launch data decides
- **GIVEN** launch data signed with the bot's token for the owner's account, the same for another account, the
  owner's signed with another token, and the owner's older than `DUQ_CLIENT_LAUNCH_AGE`
- **WHEN** a method is called with each
- **THEN** the first is answered, and the other three are `unauthenticated` with no action called

### Requirement: The installation serves its client over direct HTTPS

The core SHALL serve `ClientService` and the client's page over TLS on `DUQ_CLIENT_ADDR` using Let's Encrypt
TLS-ALPN-01 (`certmagic`), storing certificates in `DUQ_CLIENT_CERT_DIR`. When `DUQ_CLIENT_ORIGIN` has an IP
address host, it SHALL request the `shortlived` ACME profile; when it has a domain name host, it SHALL use the
default profile.

#### Scenario: The client is reached over HTTPS by IP without a domain
- **GIVEN** the production installation with `DUQ_CLIENT_ORIGIN=https://<server-ip>` and `DUQ_CLIENT_PORT=443`
- **WHEN** the owner opens the client from the chat
- **THEN** the client connects over valid HTTPS and lists the connected servers

#### Scenario: Pipeline: IP hosts select the shortlived ACME profile
- **WHEN** the ACME profile is chosen for an IPv4 address, an IPv6 address, and a domain name
- **THEN** the IPv4 and IPv6 addresses return `shortlived`, and the domain name returns empty

### Requirement: Duq shows the owner where to act in the client

When a connection outside the client stops at a key or begins a sign-in, Duq SHALL send the owner a message with the
button `Open Duq` that opens `DUQ_CLIENT_ORIGIN` at `/#/connectors/<name>`. For a key it SHALL tell the model only
that the owner was shown where to give it.

#### Scenario: Pipeline: The button opens the server in the client
- **GIVEN** `DUQ_CLIENT_ORIGIN` equal to `https://203.0.113.10`
- **WHEN** the model connects the server `srv`, which needs a key
- **THEN** the owner is sent `<title> needs a key: <description>` with the button `Open Duq` that opens
  `https://203.0.113.10/#/connectors/srv`
- **AND** the tool's result is `<title> needs a key. Duq showed the owner where to give it.`

#### Scenario: Pipeline: A sign-in is shown with the button
- **GIVEN** `DUQ_CLIENT_ORIGIN` equal to `https://203.0.113.10` and a server `srv` that answers 401
- **WHEN** the model connects it
- **THEN** the owner is sent `<title> asks for a sign-in.` with the button `Open Duq` that opens
  `https://203.0.113.10/#/connectors/srv`

### Requirement: The configuration of client-interface

The core SHALL read `DUQ_CLIENT_ORIGIN` (`https://<host>` without a path), `DUQ_CLIENT_ADDR`,
`DUQ_CLIENT_CERT_DIR` (absolute path), and `DUQ_CLIENT_LAUNCH_AGE` (seconds above zero) with no defaults in code;
missing or refused values SHALL stop the core with an error naming the variable.

#### Scenario: Pipeline: Wrong client configuration stops the core
- **WHEN** the core is started without `DUQ_CLIENT_LAUNCH_AGE`, with it equal to `0`, without `DUQ_CLIENT_ORIGIN`,
  with `http://` in `DUQ_CLIENT_ORIGIN`, without `DUQ_CLIENT_ADDR`, or without `DUQ_CLIENT_CERT_DIR`
- **THEN** each start fails, and its error names the variable

### Requirement: ClientService authenticates paired nodes alongside Telegram launch data

`ClientService` (`cmd/duq` launch validator) SHALL authenticate both `Authorization: tma <initData>` for the Telegram owner and `Authorization: node <id-or-name>:<DUQ_NODE_KEY>` verified in constant time against `secrets.Node(name)` for paired nodes.

#### Scenario: Pipeline: ClientService accepts valid paired-node key and rejects wrong or revoked keys
- **GIVEN** `launchValidator` with a paired node `"laptop"` (UUID `id`) and stored key hash in `secrets`
- **WHEN** requests arrive with `Authorization: node laptop:<key>`, `Authorization: node <id>:<key>`, a wrong key, and after removing `secrets.Node("laptop")`
- **THEN** both valid name and UUID credentials succeed, while the wrong key and revoked key return an error

### Requirement: ClientService serves telemetry snapshots through the shared telemetry action

`ClientService` SHALL expose `GetTelemetry(GetTelemetryRequest) returns (GetTelemetryResponse)` authenticated by the launch/node auth interceptor, delegating to `client.TelemetryReader` (`Telemetry(ctx, window)`), mapping `ErrInvalidTelemetryWindow` to `invalid_argument`, and returning `unimplemented` when no reader is configured (`A-26`).

#### Scenario: Pipeline: ClientService GetTelemetry delegates to TelemetryReader and rejects invalid windows
- **GIVEN** `client.Handler` wired with `WithTelemetry` returning a `TelemetrySnapshot` for `"24h"` and `ErrInvalidTelemetryWindow` for `"bad"`
- **WHEN** `GetTelemetry` is called with `"24h"` and `"bad"`
- **THEN** `"24h"` returns the mapped `GetTelemetryResponse` with turns, tokens, engines, tools, failures, and spans, and `"bad"` returns `invalid_argument`

#### Scenario: Owner client fetches live telemetry snapshot from production
- **GIVEN** the production installation with authenticated client credentials
- **WHEN** `ClientService.GetTelemetry` is called with `{"window": "24h"}`
- **THEN** it returns HTTP 200 with live `uptime_seconds`, durable turn/token counts, and recent OpenTelemetry spans

### Requirement: ClientService manages skills through the shared skill actions
`ClientService` SHALL expose `ListSkills`, `GetSkill`, `SaveSkill`, and `DeleteSkill` authenticated by the launch/node auth interceptor, delegating to `client.SkillActions` (`List`, `Get`, `Save`, `Delete`), mapping `ErrInvalidSkill` to `invalid_argument` and `ErrSkillNotFound` to `not_found`, and returning `unimplemented` when unconfigured (`A-26`).

#### Scenario: Pipeline: ClientService skill RPCs delegate to SkillActions and map validation and not-found errors
- **GIVEN** `client.Handler` wired with `WithSkills`
- **WHEN** `SaveSkill`, `ListSkills`, `GetSkill`, and `DeleteSkill` are called with valid skills, an invalid skill, and an unknown skill name
- **THEN** valid calls delegate 1-to-1 to `SkillActions`, invalid inputs return `invalid_argument`, and missing skills return `not_found`

### Requirement: ClientService lists and cancels node file transfers
`ClientService` SHALL expose `ListNodeTransfers` and `CancelNodeTransfer` authenticated by the launch/node auth interceptor, delegating to `client.NodeTransfers` (`ListTransfers`, `CancelTransfer`, `A-4`, `A-26`), mapping empty IDs to `invalid_argument`, unknown IDs to `not_found`, finished transfers to `failed_precondition`, and returning `unimplemented` when `NodeTransfers` is unset.

#### Scenario: Pipeline: ClientService ListNodeTransfers and CancelNodeTransfer delegate to NodeTransfers
- **GIVEN** `client.Handler` wired with `WithNodeTransfers` returning active (`running`, `waiting`) and recent transfers
- **WHEN** `ListNodeTransfers` and `CancelNodeTransfer` are called for active, missing, invalid, and already-finished IDs
- **THEN** `ListNodeTransfers` returns the mapped transfers (including `waiting_for`, byte/file progress, rate, ETA, and `via`), `CancelNodeTransfer` cancels active `running` or `waiting` transfers, and invalid, missing, and finished IDs map to `invalid_argument`, `not_found`, and `failed_precondition`

### Requirement: ClientService serves engine subscription quota
`ClientService` SHALL expose `GetEngineQuota(GetEngineQuotaRequest) returns (GetEngineQuotaResponse)` authenticated by the launch/node auth interceptor, delegating 1-to-1 to `client.EngineQuotaReader` (`Quota(ctx, refresh)`), and returning `unimplemented` when `WithEngineQuota` is unset (`A-26`).

#### Scenario: Pipeline: ClientService GetEngineQuota delegates to EngineQuotaReader
- **GIVEN** `client.Handler` wired with `WithEngineQuota` returning subscription quota groups for `"antigravity"`
- **WHEN** `GetEngineQuota` is called with `refresh: false` and `refresh: true`
- **THEN** `ClientService.GetEngineQuota` forwards `refresh` to `EngineQuotaReader.Quota` and returns `engine`, `supported`, and mapped `QuotaGroup` buckets
