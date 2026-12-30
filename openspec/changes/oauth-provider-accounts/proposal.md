# Proposal: Provider-Level Multi-Account OAuth & Uniform Tool Account Selection

## Why

Curated Google Workspace MCP connectors (`gmail`, `google-calendar`, `google-drive`, `google-docs`, `google-sheets`) are five distinct stateless MCP endpoints authenticating against the same Google OAuth 2.0 application. Binding OAuth grants 1-to-1 to a single connector row (`oauth/<connector_id>`) forced separate sign-ins per Google product and prevented connecting multiple Google accounts (for example, the owner's personal account and Duq's own Google account) without duplicating connectors and tool definitions.

## What Changes

- Store pre-registered OAuth provider grants at the provider level (`secrets.OAuthProvider(<provider_id>)`), keyed by signed-in account identity (`email` extracted from OIDC `id_token` or token metadata) with a primary `default` account and granted `scopes`.
- Share provider accounts across all connectors of the same `(issuer, client_id)` whose required `scopes` are covered, so signing in once connects sibling Google Workspace connectors without redundant OAuth prompts.
- Always expose a uniform optional `account` property (`enum` of connected accounts, `default` set to the primary account) on every tool of an OAuth provider connector—whether one or multiple accounts are connected—stripping `account` before forwarding arguments to the remote MCP server, routing the call through that account's token, and recording the resolved account on approval cards.
- Add `add_account` on `connectors_connect` / `ClientService.Connect` (using `prompt=select_account consent`) and `account` on `connectors_remove` / `ClientService.RemoveConnector`, plus account management UI in the Mini App.

## Impact

- `internal/secrets` (`OAuthProvider`)
- `internal/connectors`, `internal/connectors/mcp`, `internal/connectors/manager`
- `proto/duq/client/v1/client.proto`, `internal/gen`, `internal/client`, `web/`
