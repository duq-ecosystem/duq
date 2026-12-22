## ADDED Requirements

### Requirement: The engine adapter of a name is looked up by one function

The adapter of a name SHALL be looked up by one function, `Named` of `internal/engine/adapter`, which `Get` of the
registry calls with the registry's map and the installer with the engines it is given. It SHALL refuse an unknown
name with `unknown engine "<name>": one of <the names, sorted>`.

#### Scenario: Pipeline: The lookup of an unknown engine names the engines there are

- **GIVEN** the adapters named `provider` and `vendor`
- **WHEN** the adapter named `gpt` is looked up among them
- **THEN** the error is `unknown engine "gpt": one of provider, vendor`

## MODIFIED Requirements

### Requirement: The package internal/engine/registry lists the adapters
`internal/engine/registry` SHALL hold the one map of the engine adapters by name, with `Get`, the adapter of a name,
`Names`, the names sorted, and `Adapters`, the map. It SHALL be the
only importer of `internal/engine/native`, `internal/engine/claude` and `internal/engine/antigravity`, and only
`cmd/duq`, `internal/install` and `internal/provision` SHALL import it.

#### Scenario: Pipeline: An engine adapter is imported by the registry only
- **WHEN** a file outside `internal/engine/registry` imports `internal/engine/native`
- **THEN** the linter fails the pipeline

#### Scenario: Pipeline: An unknown engine is refused by name
- **WHEN** the core is started with `DUQ_ENGINE=nothing`
- **THEN** it exits with a non-zero code and
  `duq: DUQ_ENGINE: unknown engine "nothing": one of antigravity, claude, native`
