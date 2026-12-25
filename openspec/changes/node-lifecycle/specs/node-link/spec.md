## MODIFIED Requirements

### Requirement: A paired node carries an optional user display title

`duq node --name <name> --title <title>`, `SetTitle`, and `ClientService.RenameNode` SHALL trim whitespace and persist `title` on the `nodes` row for `<name>`. `duq-node` SHALL read optional `DUQ_NODE_TITLE` and report trimmed `title` in `NodeService.InfoResponse.title`. On tunnel acceptance, `link.Link` SHALL pass `InfoResponse.title` to `nodes.Store.Upsert`, which SHALL set `nodes.title` only when `nodes.title` is currently empty so owner renames persist across reconnects.

#### Scenario: Pipeline: Paired node user title is stored and preserved across reconnects
- **GIVEN** a `nodes.Store` row for `alpha` with `title` set via `SetTitle`
- **WHEN** `Upsert` runs with `Title == ""` or an older `Title` on reconnect
- **THEN** the existing non-empty `nodes.title` is preserved, while `SetTitle` updates it explicitly

## ADDED Requirements

### Requirement: Complete paired node lifecycle: invite, one-command install, upgrade, and removal

Duq SHALL provide 15-minute single-use node invites (`/node-install/{token}` assets non-consuming on `GET`, atomic one-time `POST /claim` on `DUQ_CLIENT_ORIGIN`), `duq-node` lifecycle commands (`install --user`, `upgrade`, `uninstall`), remote `Upgrade` with SHA-256-verified `DownloadBinary`, and node removal that revokes `secrets.Node(name)`, deletes the `nodes` row, and disconnects active tunnels and streams while protecting the local server node.

#### Scenario: Pipeline: Node invite script does not burn token on GET and claims once on POST
- **GIVEN** a valid invite created for a node
- **WHEN** `GET /node-install/{token}` is requested twice, then `POST /node-install/{token}/claim` twice
- **THEN** both `GET`s return the installer script, the first `POST` returns credentials and TLS pin, and the second `POST` fails

#### Scenario: Pipeline: Remote node upgrades binary over tunnel with SHA-256 verification
- **GIVEN** a connected node joined to `link.Link` serving a binary via `NodeUpdateService.DownloadBinary`
- **WHEN** `link.Upgrade` requests `Upgrade`
- **THEN** the node downloads and verifies SHA-256, calls `ReplaceExecutable` with the binary bytes, and exits cleanly so the service manager restarts it

#### Scenario: Pipeline: Removing a paired node revokes its secret and disconnects its tunnel
- **GIVEN** a connected non-local node with a stored key hash and `nodes` row
- **WHEN** `nodes_remove` or `RemoveNode` removes it
- **THEN** `secrets.Node(name)` is deleted, the `nodes` row is deleted, and `Disconnect` closes its active tunnel
