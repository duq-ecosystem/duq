## ADDED Requirements

### Requirement: Mini App manages multiple OAuth accounts on provider connectors

`ClientService` and the Mini App SHALL expose connected accounts, default account, and multi-account support on `Connector`, start additional account sign-ins via `ConnectRequest.add_account`, and disconnect an individual account via `RemoveConnectorRequest.account` without removing the connector.

#### Scenario: Pipeline: ClientService and Mini App list, add, and remove OAuth provider accounts
- **GIVEN** a connected OAuth provider connector exposing `supports_accounts: true`, `default_account: "owner@example.com"`, and `accounts: ["owner@example.com", "duq@example.com"]`
- **WHEN** the client lists connectors, triggers `+ Add account`, and disconnects `duq@example.com`
- **THEN** `ClientService.Connect` forwards `add_account: true` to `AddAccount`, `ClientService.RemoveConnector` forwards `account: "duq@example.com"` to `RemoveAccount`, and the Mini App renders the account badges, `+ Add account` action, and per-account disconnect control
