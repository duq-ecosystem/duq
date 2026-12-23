## ADDED Requirements

### Requirement: Processes and network boundaries of Duq

The stack SHALL include process `P-7` (`voice`, running `duq-voice`) on an internal Docker network `voice` shared with `P-1` alone (`A-1`, `A-24`). `P-7` SHALL have no connection to `P-2` (Postgres), no public port, and no Duq secrets.

#### Scenario: Pipeline: Architecture rules document P-7 and internal ACP boundary
- **GIVEN** `docs/architecture.md`
- **WHEN** `P-7` and `A-17` are checked
- **THEN** `P-7` is documented as `voice` on network `voice` with `P-1` alone, and `A-17` permits internal ACP exclusively on the private `voice` network between `P-1` and `P-7`
