## ADDED Requirements

### Requirement: Mini App displays node UUID and edits node description

`AddNodeScreen` and `NodeDetailScreen` in `web/` SHALL allow setting and updating a node's `description` for Duq and SHALL display the node's immutable UUID `id` alongside its technical slug `name`.

#### Scenario: Pipeline: Mini App displays node UUID and edits node description
- **GIVEN** `GetStatus` returning a paired node with `id`, `name`, `title`, and `description`
- **WHEN** the owner opens the node detail screen, edits the description, and saves
- **THEN** the screen displays the node's `id` and calls `RenameNode` with `{ name, title, description }`
