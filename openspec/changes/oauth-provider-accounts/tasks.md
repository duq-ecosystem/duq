## 1. Provider Account Vault, Uniform Tool Schema & Multi-Account Routing

- [x] 1.1 Add `secrets.OAuthProvider`, extract OIDC `id_token` / token `account` and `scopes` in `internal/connectors/mcp`, and implement shared provider multi-account storage, `AddAccount`, `RemoveAccount`, and uniform `account` schema/card/call routing in `internal/connectors/manager` with TDD pipeline tests.

## 2. ClientService & Mini App Multi-Account Support

- [x] 2.1 Extend `duq.client.v1` (`Connector`, `ConnectRequest.add_account`, `RemoveConnectorRequest.account`), regenerate Go/TS bindings, wire `internal/client`, and add multi-account listing, `+ Add account`, and per-account removal in `web/` with Vitest and Go pipeline tests.
