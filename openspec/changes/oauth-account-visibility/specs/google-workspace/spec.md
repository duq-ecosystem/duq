## MODIFIED Requirements

### Requirement: Pre-registered OAuth providers share multi-account grants and expose uniform account selection

Pre-registered OAuth connectors SHALL store grants per provider and account email, share scope-covering accounts across sibling connectors, surface connected accounts in `tools.Group.Note`, `tools.Group.Instructions`, and managing tool descriptions without session memory, and inject an optional `account` field (`enum` of connected accounts, default primary) on every tool, stripping it on wire calls and stamping `[<account>]` on approval cards.

#### Scenario: Pipeline: Provider accounts are shared across connectors and every tool exposes account
- **GIVEN** two curated connectors (`gmail` and `google-calendar`) sharing the same pre-registered OAuth `(issuer, client_id)` and unified scopes
- **WHEN** `gmail` signs in as `owner@example.com` (via OIDC `id_token` email) and `google-calendar` is then connected
- **THEN** `google-calendar` connects immediately without beginning a second sign-in, every offered tool of both connectors carries an optional `account` schema property (`enum: ["owner@example.com"]`, `default: "owner@example.com"`), and calling a tool without `account` forwards clean arguments (without `account`) using `owner@example.com`'s Bearer token

#### Scenario: Pipeline: Adding and removing a second OAuth account updates tool enum and approval cards
- **GIVEN** a connected `gmail` provider connector signed in as `owner@example.com`
- **WHEN** `connectors_connect` with `add_account: true` signs in `duq@example.com` (`prompt=select_account consent`), tools are called for each account, and `duq@example.com` is later removed via `connectors_remove` with `account: "duq@example.com"`
- **THEN** while both accounts are connected, every tool schema lists `enum: ["owner@example.com", "duq@example.com"]` with `default: "owner@example.com"`, calls with `account: "duq@example.com"` send `duq@example.com`'s Bearer token with `account` stripped from wire arguments, approval cards stamp and display `[duq@example.com]`, and removing `duq@example.com` leaves `gmail` connected with `owner@example.com` alone

#### Scenario: Pipeline: A fresh session discovers all connected OAuth accounts without conversation memory
- **GIVEN** sealed provider grants for `owner@example.com` (default) and `duq@example.com` in `secrets` and a brand-new `manager.Manager` and `discovery.Discovery` instance with cold in-memory tool caches
- **WHEN** tools are listed and `tool_search` and `tool_describe` are called on `gmail`
- **THEN** before any MCP server is contacted, `tool_search`'s `Servers:` description already lists `gmail: not read yet, a search reads it [accounts: owner@example.com (default), duq@example.com]`, managing tool descriptions document connected OAuth accounts, `add_account`, and `account` disconnect, and both `tool_search` and `tool_describe` return group `instructions` naming `owner@example.com (default), duq@example.com` alongside `account` `enum: ["owner@example.com", "duq@example.com"]`
