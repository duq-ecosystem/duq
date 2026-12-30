## Why

Users expect to connect Google Workspace (`Gmail`, `Google Calendar`, `Google Drive`, `Google Docs`, `Google Sheets`) in one click from chat or the Mini App without ever opening Google Cloud Console or creating a `Client ID` / `Client Secret`. Google's official remote MCP servers (`gmailmcp.googleapis.com`, `calendarmcp.googleapis.com`, `drivemcp.googleapis.com`, `docsmcp.googleapis.com`, `sheetsmcp.googleapis.com`) expose all tools natively over Streamable HTTP MCP, but answer `HTTP 200` to unauthenticated `initialize` and `tools/list` while requiring pre-registered Google OAuth 2.0 credentials (`accounts.google.com`) with explicit scopes and `access_type=offline` refresh-token parameters.

## What Changes

- **Pre-registered OAuth provider metadata on curated connectors (`internal/connectors`, `internal/migrations`)**: `connectors.Connector` carries optional `OAuth *connectors.OAuthProvider` (`issuer`, `client_id`, `token_url`, `scopes`, `params`), persisted in `connectors.oauth` (`0026_connectors_oauth.sql`) and read from `duq-hub`'s `/catalog/connectors`.
- **Immediate 1-click sign-in on pre-registered OAuth connectors (`internal/connectors/manager`)**: Connecting a connector that declares `OAuth` and has no kept `oauth/<id>` grant begins its OAuth sign-in immediately instead of treating an unauthenticated `200` `tools/list` response as already signed in.
- **Pre-registered OAuth client, scope filtering, authorization params, and stateless hub token relay (`internal/connectors/mcp`)**: When `OAuth.Provider` is present, the MCP OAuth handler configures `PreregisteredClient`, filters scopes to `Provider.Scopes` (avoiding poison scopes such as `gmail.metadata`), appends `Provider.Params` (such as `access_type=offline` and `prompt=consent`) to the authorization link, authorizes up front before listing tools when no grant is kept, and exchanges and renews tokens through `Provider.TokenURL` (`<DUQ_HUB_URL>/oauth/token/google`) while keeping the sealed grant in `secrets` (`oauth/<id>`) on the user's own Duq installation alone.

## Capabilities

### New Capabilities
- `google-workspace`: Connect and use Google's official remote MCP servers (`gmail`, `google-calendar`, `google-drive`, `google-docs`, `google-sheets`) with 1-click Google sign-in via `duq-hub`.

### Modified Capabilities
- `connector-sign-in`: Support pre-registered OAuth provider metadata (`oauth`) declared by curated catalog connectors alongside Client ID Metadata Documents and Dynamic Client Registration (`A-5`).

## Impact

- Affected packages: `internal/connectors`, `internal/connectors/connectorstest`, `internal/connectors/postgres`, `internal/connectors/manager`, `internal/connectors/mcp`, `internal/migrations`, `docs/capabilities.md`.
- Wire contract (`A-5`): Matches `duq-hub` change `oauth-provider-broker` (`GET /catalog/connectors` `oauth` object and `POST /oauth/token/{provider}`).
