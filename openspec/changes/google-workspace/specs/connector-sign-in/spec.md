## ADDED Requirements

### Requirement: Pre-registered OAuth metadata on curated connectors

`connectors.Connector` SHALL carry optional `OAuth *connectors.OAuthProvider` (`issuer`, `client_id`, `token_url`, `scopes`, `params`), persisted by `connectors.Store` and read from `GET <hub>/catalog/connectors`. Connecting a connector with non-nil `OAuth` and no kept `oauth/<id>` grant SHALL begin OAuth sign-in immediately using `PreregisteredClient`, filtered `scopes`, extra authorization `params`, and `token_url` for token exchange and renewal (`A-5`).

#### Scenario: Pipeline: Store persists pre-registered OAuth provider metadata on connectors
- **GIVEN** a connector with `OAuthProvider` (`issuer`, `client_id`, `token_url`, `scopes`, `params`)
- **WHEN** it is added to `connectors.Store` and read back via `Get` and `List`
- **THEN** both `Get` and `List` return the exact `OAuthProvider` fields without sharing mutable slices or maps
