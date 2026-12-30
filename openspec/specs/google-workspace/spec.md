# google-workspace Specification

## Purpose

Connects Google's official cloud MCP servers for Gmail, Google Calendar, Google Drive, Google Docs, and Google Sheets through a single 1-click Google OAuth consent link using pre-registered catalog OAuth metadata, with zero user-created OAuth client credentials.

## Requirements

### Requirement: Official Google Workspace MCP connectors sign in with one link

Curated Google Workspace MCP connectors (`gmail`, `google-calendar`, `google-drive`, `google-docs`, `google-sheets`) with pre-registered Google OAuth metadata SHALL ask the owner for a 1-click Google sign-in link when `connectors_connect` is approved, asking for no `Client ID`, `Client Secret`, or `/key`. After sign-in, read-only tools of those checked connectors SHALL run as `free` by default, mutating tools SHALL run as `asks`, and expired tokens SHALL renew via `token_url`.

#### Scenario: The owner connects Gmail and Google Calendar in one click and runs a tool
- **GIVEN** the production installation and the curated Google Workspace connectors published on `duq-hub`
- **WHEN** the owner asks Duq to connect Gmail and Google Calendar, approves the connection cards, signs in once in Google's browser consent screen, and asks Duq to check unread mail and today's calendar events
- **THEN** Duq connects both servers without asking for any key or Google Cloud Console step, their read-only tools answer directly from `gmailmcp.googleapis.com` and `calendarmcp.googleapis.com`, and mutating tools remain gated behind owner approval

#### Scenario: Pipeline: A pre-registered OAuth connector whose server lists tools without a token still signs in first
- **GIVEN** a curated `streamable-http` connector `gmail` whose server answers 200 to unauthenticated `initialize` and `tools/list` while serving Protected Resource Metadata for `https://accounts.google.com`, with `oauth` (`issuer: "https://accounts.google.com"`, `client_id: "google-cid"`, `token_url: "https://duq.example/oauth/token/google"`, `scopes: ["https://www.googleapis.com/auth/gmail.modify"]`, `params: {"access_type":"offline","prompt":"consent"}`)
- **WHEN** `gmail` is connected, the return delivers the authorization code, and an expired access token is later used to call a read-only tool
- **THEN** `Connect` immediately returns `Gmail asks for a sign-in. The owner opens: <URL>` carrying `client_id=google-cid`, `scope=https://www.googleapis.com/auth/gmail.modify`, `access_type=offline`, and `prompt=consent` (without `gmail.metadata`), exchanges and later renews the token at `https://duq.example/oauth/token/google`, keeps the grant sealed in `oauth-provider/<provider_id>`, and runs the checked read-only tool freely with the renewed Bearer token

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
