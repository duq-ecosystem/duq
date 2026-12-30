# google-workspace Specification

## Purpose

Connects Google's official cloud MCP servers for Gmail, Google Calendar, Google Drive, Google Docs, and Google Sheets through a single 1-click Google OAuth consent link using pre-registered catalog OAuth metadata, with zero user-created OAuth client credentials.

## Requirements

### Requirement: Official Google Workspace MCP connectors sign in with one link

Curated Google Workspace MCP connectors (`gmail`, `google-calendar`, `google-drive`, `google-docs`, `google-sheets`) with pre-registered Google OAuth metadata SHALL ask the owner for a 1-click Google sign-in link when `connectors_connect` is approved, asking for no `Client ID`, `Client Secret`, or `/key`. After sign-in, read-only tools of those checked connectors SHALL run as `free` by default, mutating tools SHALL run as `asks`, and expired tokens SHALL renew via `token_url`.

#### Scenario: The owner connects Gmail and Google Calendar in one click and runs a tool
- **GIVEN** the production installation and the curated Google Workspace connectors published on `duq-hub`
- **WHEN** the owner asks Duq to connect Gmail and Google Calendar, approves the connection cards, signs in once per link in Google's browser consent screen, and asks Duq to check unread mail and today's calendar events
- **THEN** Duq connects both servers without asking for any key or Google Cloud Console step, their read-only tools answer directly from `gmailmcp.googleapis.com` and `calendarmcp.googleapis.com`, and mutating tools remain gated behind owner approval

#### Scenario: Pipeline: A pre-registered OAuth connector whose server lists tools without a token still signs in first
- **GIVEN** a curated `streamable-http` connector `gmail` whose server answers 200 to unauthenticated `initialize` and `tools/list` while serving Protected Resource Metadata for `https://accounts.google.com`, with `oauth` (`issuer: "https://accounts.google.com"`, `client_id: "google-cid"`, `token_url: "https://duq.example/oauth/token/google"`, `scopes: ["https://www.googleapis.com/auth/gmail.modify"]`, `params: {"access_type":"offline","prompt":"consent"}`)
- **WHEN** `gmail` is connected, the return delivers the authorization code, and an expired access token is later used to call a read-only tool
- **THEN** `Connect` immediately returns `Gmail asks for a sign-in. The owner opens: <URL>` carrying `client_id=google-cid`, `scope=https://www.googleapis.com/auth/gmail.modify`, `access_type=offline`, and `prompt=consent` (without `gmail.metadata`), exchanges and later renews the token at `https://duq.example/oauth/token/google`, keeps the grant sealed in `oauth/<id>`, and runs the checked read-only tool freely with the renewed Bearer token
