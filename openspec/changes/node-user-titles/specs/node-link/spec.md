## ADDED Requirements

### Requirement: A paired node carries an optional user display title

`duq node --name <name> --title <title>` SHALL trim whitespace and, when non-empty, persist `title` on the `nodes` row for `<name>`. `duq-node` SHALL read optional `DUQ_NODE_TITLE` and report trimmed `title` in `NodeService.InfoResponse.title`. On tunnel acceptance, `link.Link` SHALL pass `InfoResponse.title` to `nodes.Store.Upsert`, which SHALL update `nodes.title` when non-empty and preserve any existing `nodes.title` when `InfoResponse.title` is empty.

#### Scenario: Pipeline: Paired node user title is stored and preserved across reconnects
- **GIVEN** a `nodes.Store` row for `alpha` with `title` set via `SetTitle` (or `Upsert`)
- **WHEN** `Upsert` runs with `Title == ""` on reconnect, and later with a non-empty `Title`
- **THEN** the empty-title `Upsert` preserves the existing `title`, and the non-empty `Upsert` updates it
