## MODIFIED Requirements

### Requirement: Every package has one strict import rule
The linter SHALL hold one strict rule per package under `internal/` and `cmd/`, allowing exactly its imports, and a
last rule refusing every import of this module to a package no rule names. Each double `<port>test` and each adapter
of Postgres SHALL have a rule of its own; the last rule SHALL name each package it leaves to another rule by its path,
not by a pattern. `docs/architecture.md` SHALL state the layers and name the linter configuration as the one list of
imports.

#### Scenario: Pipeline: A package without a rule fails the linter
- **WHEN** the linter checks a new package under `internal/` that imports a package of this module and that no rule
  names
- **THEN** it fails

#### Scenario: Pipeline: A new directory of doubles without a rule fails the linter
- **WHEN** the linter checks a new package `internal/<port>/<port>test` that imports a package of this module and
  that no rule names
- **THEN** it fails
