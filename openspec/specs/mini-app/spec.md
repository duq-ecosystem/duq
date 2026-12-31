# mini-app Specification

## Purpose

The `mini-app` capability provides the Telegram Mini App served directly from the core's HTTPS origin, enabling the owner to manage MCP connectors, API keys, OAuth sign-in, tool states, and active engines via `ClientService` authenticated with Telegram launch data.

## Requirements

### Requirement: Duq has a client in Telegram

The core SHALL serve the Mini App at its client origin and SHALL set it as the menu button `Duq` of the owner's chat at
its start. The Mini App SHALL call the core only through `ClientService`, with the launch data Telegram gave it.

#### Scenario: The owner opens Duq from the chat
- **GIVEN** the production installation
- **WHEN** the owner presses the menu button `Duq` in the bot's chat
- **THEN** Telegram opens a page in Duq's dark and yellow brand palette that lists the connectors

#### Scenario: Pipeline: Every call carries the launch data
- **GIVEN** the page with the launch data `d`
- **WHEN** any screen calls a method
- **THEN** the request has `Authorization: tma d`

#### Scenario: Pipeline: The page is in the program
- **WHEN** `GET /` is called on `webapp.Handler()`
- **THEN** the answer is the page's `index.html`

### Requirement: The owner manages the connected servers in the client

The Mini App SHALL show the connected servers and, for one server, its tools with their states; it SHALL let the
owner set a tool's state, refresh the server, and remove it after a confirmation.

#### Scenario: The owner turns a tool off
- **GIVEN** a connected server on production
- **WHEN** the owner opens it in the Mini App and sets one of its tools to `off`
- **THEN** the next answer of Duq in the chat cannot use that tool, and `/connectors` shows it `off`

#### Scenario: Pipeline: A switch calls the method
- **GIVEN** the screen of `srv` with the tool `x` in `asks`
- **WHEN** `free` is pressed for `x`
- **THEN** `SetTools` is called once with `srv`, `x`, `free`, and the screen shows `x` as `free`

#### Scenario: Pipeline: Removing asks first
- **WHEN** `Remove` is pressed on the screen of `srv`, and the confirmation is declined, then accepted
- **THEN** `RemoveConnector` is called once, after the second press, and the list is shown

### Requirement: The owner connects a server in the client

The Mini App SHALL show the shipped servers and the catalogue's by a search and connect the one pressed; a
server that is not shipped with Duq SHALL carry the label `Not checked by Duq`. For a
server that waits for a key it SHALL take the key in a field and show that it is being tried until the answer comes; for one that waits for a sign-in it SHALL open the
sign-in in the browser and show the server connected when the owner returns.

#### Scenario: The owner connects a server with a sign-in in the client
- **GIVEN** the production installation
- **WHEN** the owner opens `Add connector`, presses a server that asks for a sign-in, presses `Sign in`, allows the
  access in the browser and returns to Telegram
- **THEN** the screen shows the server connected with its tools, and the owner typed nothing

#### Scenario: Pipeline: A server of the catalogue is labelled
- **GIVEN** a search that returns `context7` with `checked` and `io.example/docs` without it
- **WHEN** the screen `Add connector` shows them
- **THEN** the row of `io.example/docs` holds `Not checked by Duq`, and the row of `context7` does not

#### Scenario: The owner gives a key in the client
- **GIVEN** Duq's message that a server needs a key, with its button
- **WHEN** the owner presses the button, types the key and presses `Save`
- **THEN** the screen shows the server connected, and the journal holds no event with the key

#### Scenario: Pipeline: The key goes by its method
- **GIVEN** the screen of `srv`, which waits for a key
- **WHEN** `abc` is typed and the main button is pressed
- **THEN** `GiveKey` is called with `srv` and `abc`, and the field is emptied

#### Scenario: Pipeline: A key being tried is seen
- **GIVEN** the screen of `srv`, which waits for a key, and a `GiveKey` that has not answered yet
- **WHEN** the main button was pressed
- **THEN** the button shows its progress, a moving bar runs under the field, the state reads `connecting`, and the field
  takes no input until the answer comes

#### Scenario: Pipeline: The return from a sign-in reads the server again
- **GIVEN** the screen of `srv`, which waits for a sign-in, after `Sign in` opened its link
- **WHEN** Telegram reports `activated`
- **THEN** `ListConnectors` is called, and the screen shows the state it returned

### Requirement: The owner switches the engine in the client

The Mini App SHALL show the engines with the present one marked and switch to the one pressed after a
confirmation.

#### Scenario: The owner switches the engine by a press
- **GIVEN** the production installation on one engine, signed in to another
- **WHEN** the owner opens `Engine` in the Mini App, presses the other engine and confirms
- **THEN** Duq writes in the chat that it works on that engine

#### Scenario: Pipeline: A press switches after the confirmation
- **WHEN** an engine is pressed and the confirmation is accepted
- **THEN** `SwitchEngine` is called once with its name

### Requirement: The owner inspects voice health and paired nodes in the client

The core SHALL report live `duq-voice` gRPC health and paired node connection/voice capability status in `ClientService.GetStatus`, and the Mini App SHALL display both cleanly without cluttering the `Home` and `System` screens.

#### Scenario: Pipeline: GetStatus reports live voice health and paired nodes
- **GIVEN** `clientStatus` wired with a voice health check, `nodes.Store`, and live connected tunnels
- **WHEN** `Status` is called
- **THEN** `SystemStatus` includes real `VoiceHealthy` and sorted `Nodes` with `Connected` and `Voice` flags

#### Scenario: Mini App shows live voice health and node status without clutter
- **GIVEN** `GetStatus` returns `voiceHealthy: true` (or `false`) and paired nodes
- **WHEN** the owner views `Home` and `System` in the Mini App
- **THEN** `Home` shows `Voice & Nodes` with live health and concise node summary, and `System` shows live `Voice` health and the `Nodes` list

### Requirement: Status lists each voice-capable paired node as its own channel

`ClientService.GetStatus` SHALL include `NodeStatus.title` and replace the internal `"node"` multiplexer channel entry with each voice-capable paired node's display `title` (falling back to `name` when `title` is empty), omitting headless non-voice nodes from `Channels`. The Mini App SHALL display each node's `title` (falling back to `name`) on `Home`, `Nodes`, and `Channels`.

#### Scenario: Pipeline: GetStatus expands voice nodes as node/<name> channels
- **GIVEN** `clientStatus` with `"telegram"` and `"node"` in `channels`, paired `kitchen` (`Title="", AudioIn=true, AudioOut=true`) and `server` (`AudioIn=false, AudioOut=false`)
- **WHEN** `Status` is called
- **THEN** `SystemStatus.Channels` contains `"telegram"` and `"kitchen"` (no `"node"` multiplexer entry or headless `server`)

#### Scenario: Pipeline: GetStatus expands voice nodes by user title or name
- **GIVEN** `clientStatus` with `"telegram"` and `"node"` in `channels`, paired `living-pc` (`Title="ПК в гостиной", AudioIn=true, AudioOut=true`), `kitchen` (`Title="", AudioIn=true, AudioOut=true`), and `server` (`AudioIn=false, AudioOut=false`)
- **WHEN** `Status` is called
- **THEN** `SystemStatus.Channels` is `["telegram", "ПК в гостиной", "kitchen"]` and each `NodeStatus` carries its `Title`

### Requirement: The owner manages the node lifecycle in the client

`ClientService` SHALL expose `CreateNodeInvite`, `RenameNode`, `UpgradeNode`, and `RemoveNode`, and `GetStatusResponse` SHALL include `NestStatus` (`connected`, `version`). `Nodes` and `NodeActions` SHALL manage paired client devices exclusively (no server `local` node), while `EngineScreen` displays the server's `Nest` status and `HomeScreen` surfaces an alert if `Nest` is offline.

#### Scenario: Pipeline: ClientService manages node invite, rename, upgrade, and removal
- **GIVEN** `client.Handler` wired with `NodeActions`
- **WHEN** `CreateNodeInvite`, `RenameNode`, `UpgradeNode`, and `RemoveNode` are called
- **THEN** each delegates to `NodeActions` and returns the resulting invite, status, or target version

### Requirement: Mini App displays node UUID and edits node description

`AddNodeScreen` and `NodeDetailScreen` in `web/` SHALL allow setting and updating a node's `description` for Duq and SHALL display the node's immutable UUID `id` alongside its technical slug `name`.

#### Scenario: Pipeline: Mini App displays node UUID and edits node description
- **GIVEN** `GetStatus` returning a paired node with `id`, `name`, `title`, and `description`
- **WHEN** the owner opens the node detail screen, edits the description, and saves
- **THEN** the screen displays the node's `id` and calls `RenameNode` with `{ name, title, description }`

### Requirement: Mini App displays Linux and Windows install commands for new nodes
`AddNodeScreen` SHALL display both the Linux (`sh`) and Windows (`PowerShell`) one-command install snippets returned by `CreateNodeInviteResponse` with copy actions.

#### Scenario: Pipeline: AddNodeScreen renders and copies Windows PowerShell install command
- **GIVEN** `CreateNodeInviteResponse` with both `install_command` and `windows_install_command`
- **WHEN** the user creates a node invite in `AddNodeScreen` and clicks the Windows copy button
- **THEN** both commands are shown and `navigator.clipboard.writeText` receives `windows_install_command`

### Requirement: Mini App displays Android install link and formats Android node versions
`AddNodeScreen` SHALL display `android_install_url` returned by `CreateNodeInviteResponse` with a copy action alongside Linux and Windows install commands, and `formatNodeVersion` SHALL format `android-<rev>` versions concisely without prepending `v`.

#### Scenario: Pipeline: AddNodeScreen renders and copies Android install link
- **GIVEN** `CreateNodeInviteResponse` with `install_command`, `windows_install_command`, and `android_install_url`
- **WHEN** the user creates a node invite in `AddNodeScreen` and clicks the Android copy button
- **THEN** the Android install URL is shown and `navigator.clipboard.writeText` receives `android_install_url`

### Requirement: The owner inspects operational telemetry and failures in the Mini App

`HomeScreen` SHALL surface a concise 24h telemetry summary card navigating to `#/telemetry`, and `TelemetryScreen` SHALL display process uptime, turns/latency, token usage and cache hit percentage, per-engine and per-tool metrics, categorized failures, and live OpenTelemetry spans with `1h` / `24h` / `7d` window switching and `All` / `Errors` span filtering.

#### Scenario: Pipeline: Mini App renders TelemetryScreen metrics, failures, spans, and switches windows
- **GIVEN** `ClientService.GetTelemetry` returning turns, tokens, engine/tool stats, a failure entry, and live spans
- **WHEN** the owner opens `#/telemetry`, switches the window to `1h`, and toggles the `Errors` span filter
- **THEN** `TelemetryScreen` displays the metrics, failures, and spans, calls `GetTelemetry` with `window: "1h"`, and filters spans to errors when `Errors` is selected

### Requirement: The owner views creates edits and deletes skills in the Mini App
`HomeScreen` SHALL link to `#/skills`, and `SkillsScreens` (`#/skills`, `#/skills/new`, `#/skills/<name>`) SHALL list skills, edit `SKILL.md` and `references/` via `SaveSkill`, and delete via `DeleteSkill` after confirmation (`A-26`). On `GetSkill` load failure in edit mode, it SHALL show a retryable error without Save/Delete controls, use stable reference keys, and clear `"Saved"` on edits.

#### Scenario: Pipeline: Mini App renders SkillsScreen creates edits and deletes skills
- **GIVEN** `ClientService` serving `ListSkills`, `GetSkill`, `SaveSkill`, and `DeleteSkill`
- **WHEN** the owner opens `#/skills`, creates a new skill, opens `#/skills/<name>` to edit its `SKILL.md` and `references/` (including when `GetSkill` initially fails and is retried), and deletes it after confirmation
- **THEN** the Mini App renders the skill list, shows a retryable error state without Save/Delete controls until `GetSkill` succeeds, preserves remaining reference rows cleanly when removing an earlier row, clears the `"Saved"` notice on edit, calls `SaveSkill` on create and edit, and calls `DeleteSkill` only after confirmation

### Requirement: The owner monitors and cancels node transfers in the Mini App
`NodesScreen` in `web/` SHALL display active (`running`, `waiting`) and recent transfers from `ClientService.ListNodeTransfers` (including `"nest"` and `"phone"`) in Duq's design system (`docs/design-system.md`) with endpoints, paths, status pills, byte/file progress, rate/ETA, `lan`/`relay` route, and a confirmed cancel button for `running` and `waiting` transfers (`CancelNodeTransfer`).

#### Scenario: Pipeline: Mini App renders active running and waiting transfers with progress and cancels transfers
- **GIVEN** `ClientService.ListNodeTransfers` returning a `running` directory transfer, a `waiting` transfer involving `nest` and `phone`, and a `completed` transfer
- **WHEN** the owner opens `#/nodes` and cancels the `running` and `waiting` transfers
- **THEN** `NodesScreen` renders the endpoints, paths, progress metrics, rate/ETA, `lan`/`relay` route, and `waiting` status, confirms cancellation, and calls `CancelNodeTransfer` for each canceled transfer

### Requirement: Mini App manages multiple OAuth accounts on provider connectors

`ClientService` and the Mini App SHALL expose connected accounts, default account, and multi-account support on `Connector`, start additional account sign-ins via `ConnectRequest.add_account`, and disconnect an individual account via `RemoveConnectorRequest.account` without removing the connector.

#### Scenario: Pipeline: ClientService and Mini App list, add, and remove OAuth provider accounts
- **GIVEN** a connected OAuth provider connector exposing `supports_accounts: true`, `default_account: "owner@example.com"`, and `accounts: ["owner@example.com", "duq@example.com"]`
- **WHEN** the client lists connectors, triggers `+ Add account`, and disconnects `duq@example.com`
- **THEN** `ClientService.Connect` forwards `add_account: true` to `AddAccount`, `ClientService.RemoveConnector` forwards `account: "duq@example.com"` to `RemoveAccount`, and the Mini App renders the account badges, `+ Add account` action, and per-account disconnect control

### Requirement: The owner inspects engine subscription quota in the Mini App
When `ClientService.GetEngineQuota` reports `supported: true` with quota groups, `HomeScreen` SHALL render compact remaining percentage meters for the active model group inside the `Engine` card, and `EngineScreen` SHALL render a `Subscription quota` section with per-group `5h` and `weekly` progress bars, remaining percentages, reset countdowns, and a `Refresh` action (`refresh: true`).

#### Scenario: Pipeline: Mini App renders engine subscription quota on Home and Engine screens and refreshes it
- **GIVEN** `ClientService.GetEngineQuota` returning `supported: true` with `Gemini Models` (`5h` and `weekly` buckets) and `Claude and GPT models`
- **WHEN** the owner views `Home`, opens `#/engine`, and presses `Refresh` in `Subscription quota`
- **THEN** `Home` displays the compact `5h` and `Wk` remaining percentages on the `Engine` card, `EngineScreen` renders both quota groups with progress bars, percentages, and reset times, and pressing `Refresh` calls `GetEngineQuota` with `refresh: true`
