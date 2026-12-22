## MODIFIED Requirements

### Requirement: The configuration of signin-terminal
`duq login` SHALL read `DUQ_ENGINE`, and for an adapter without a runtime `DUQ_ENGINE_URL`, `DUQ_ENGINE_TIMEOUT`,
`DUQ_POSTGRES_DSN` and `DUQ_STORE_KEY`, each refused as the core refuses it. The core SHALL read
`DUQ_DEFAULT_CHANNEL` (string; refused when empty or when it names no registered channel adapter). None has a default in
code.

#### Scenario: Pipeline: The sign-in refuses an unknown engine
- **WHEN** `duq login` runs with `DUQ_ENGINE=nothing`
- **THEN** it exits with 1 and the one error line
  `duq: DUQ_ENGINE: unknown engine "nothing": one of antigravity, claude, native`
