## ADDED Requirements

### Requirement: ClientService lists and cancels node file transfers
`ClientService` SHALL expose `ListNodeTransfers` and `CancelNodeTransfer` authenticated by the launch/node auth interceptor, delegating to `client.NodeTransfers` (`ListTransfers`, `CancelTransfer`, `A-4`, `A-26`), mapping empty IDs to `invalid_argument`, unknown IDs to `not_found`, finished transfers to `failed_precondition`, and returning `unimplemented` when `NodeTransfers` is unset.

#### Scenario: Pipeline: ClientService ListNodeTransfers and CancelNodeTransfer delegate to NodeTransfers
- **GIVEN** `client.Handler` wired with `WithNodeTransfers` returning active (`running`, `waiting`) and recent transfers
- **WHEN** `ListNodeTransfers` and `CancelNodeTransfer` are called for active, missing, invalid, and already-finished IDs
- **THEN** `ListNodeTransfers` returns the mapped transfers (including `waiting_for`, byte/file progress, rate, ETA, and `via`), `CancelNodeTransfer` cancels active `running` or `waiting` transfers, and invalid, missing, and finished IDs map to `invalid_argument`, `not_found`, and `failed_precondition`
