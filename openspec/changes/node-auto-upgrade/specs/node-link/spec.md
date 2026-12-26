## ADDED Requirements

### Requirement: Connected nodes upgrade automatically to the core's signed revision
When `link.WithAutoUpgrade()` is enabled and a binary source and non-empty core revision are configured, `Link` SHALL check the node's `Info.version` on tunnel acceptance and asynchronously request a signed `Upgrade` whenever `version != revision`, limiting concurrent and failing attempts per node without blocking or closing the tunnel on error.

#### Scenario: Pipeline: Outdated node upgrades automatically on tunnel acceptance
- **GIVEN** a `link.Link` configured with `WithStore`, `WithNodeTargetBinary(..., "rev-v2")`, and `WithAutoUpgrade()`, and a connected node running `node.Run` at `"rev-v1"`
- **WHEN** the node opens its tunnel and is accepted
- **THEN** `Link` triggers `Upgrade` automatically, the node downloads and verifies the signed binary for its `OS`/`Arch`, calls `ReplaceExecutable`, exits cleanly, and upon reconnecting at `"rev-v2"` stays connected with `"rev-v2"` stored
