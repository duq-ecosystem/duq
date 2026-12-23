## ADDED Requirements

### Requirement: The table of models declares the model of every level

`internal/models/models.json` SHALL remain the single source of model names and context windows for `default`, `cheap`, and `strong` across every engine adapter (`A-22`). The core SHALL use `default` for primary agent turns and MAY invoke `cheap` or `strong` concurrently for internal capabilities without exposing separate model settings to the owner.

#### Scenario: Pipeline: Every registered engine adapter has models for all three levels
- **GIVEN** `models.Load()` and `registry.Names()`
- **WHEN** `Table.Check` runs
- **THEN** it verifies non-empty model names for `default`, `cheap`, and `strong` for every registered adapter
