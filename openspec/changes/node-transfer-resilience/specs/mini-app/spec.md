## ADDED Requirements

### Requirement: The owner monitors and cancels node transfers in the Mini App
`NodesScreen` in `web/` SHALL display active (`running`, `waiting`) and recent transfers from `ClientService.ListNodeTransfers` (including `"nest"` and `"phone"`) in Duq's design system (`docs/design-system.md`) with endpoints, paths, status pills, byte/file progress, rate/ETA, `lan`/`relay` route, and a confirmed cancel button for `running` and `waiting` transfers (`CancelNodeTransfer`).

#### Scenario: Pipeline: Mini App renders active running and waiting transfers with progress and cancels transfers
- **GIVEN** `ClientService.ListNodeTransfers` returning a `running` directory transfer, a `waiting` transfer involving `nest` and `phone`, and a `completed` transfer
- **WHEN** the owner opens `#/nodes` and cancels the `running` and `waiting` transfers
- **THEN** `NodesScreen` renders the endpoints, paths, progress metrics, rate/ETA, `lan`/`relay` route, and `waiting` status, confirms cancellation, and calls `CancelNodeTransfer` for each canceled transfer
