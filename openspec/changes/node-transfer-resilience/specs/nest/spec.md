## ADDED Requirements

### Requirement: Server file streaming and directory listing over nest
`internal/nest` SHALL define the 4-method `nest.Files` interface (`StatPartial`, `ReadFile`, `WriteFile`, `ListDir`, `A-4`), served over `duq.nest.v1.NestService` by `internal/nest/daemon` and `internal/nest/host` reusing `pkg/node` and `pkg/node/local` without duplicating file streaming or `.duqpart` logic. `internal/nest/link` SHALL notify `OnConnect` subscribers on reverse-tunnel acceptance (`A-18`).

#### Scenario: Pipeline: Nest link and daemon stream ReadFile, WriteFile, StatPartial, and ListDir
- **GIVEN** `nestlink.Link` and `nestdaemon.Run` connected in one process with a configured file store and directory lister
- **WHEN** `OnConnect` is subscribed, the daemon connects, `ListDir` inspects a directory, and `WriteFile`, `StatPartial`, and `ReadFile` stream and resume a multi-chunk file with SHA-256 verification
- **THEN** `OnConnect` fires on tunnel acceptance without polling, `ListDir` returns the entries, interrupted writes preserve partial bytes reported by `StatPartial`, resumed `WriteFile` verifies full-file SHA-256 on commit, and `ReadFile` streams matching bytes and digest
