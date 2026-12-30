## ADDED Requirements

### Requirement: The owner inspects engine subscription quota in the Mini App
When `ClientService.GetEngineQuota` reports `supported: true` with quota groups, `HomeScreen` SHALL render compact remaining percentage meters for the active model group inside the `Engine` card, and `EngineScreen` SHALL render a `Subscription quota` section with per-group `5h` and `weekly` progress bars, remaining percentages, reset countdowns, and a `Refresh` action (`refresh: true`).

#### Scenario: Pipeline: Mini App renders engine subscription quota on Home and Engine screens and refreshes it
- **GIVEN** `ClientService.GetEngineQuota` returning `supported: true` with `Gemini Models` (`5h` and `weekly` buckets) and `Claude and GPT models`
- **WHEN** the owner views `Home`, opens `#/engine`, and presses `Refresh` in `Subscription quota`
- **THEN** `Home` displays the compact `5h` and `Wk` remaining percentages on the `Engine` card, `EngineScreen` renders both quota groups with progress bars, percentages, and reset times, and pressing `Refresh` calls `GetEngineQuota` with `refresh: true`
