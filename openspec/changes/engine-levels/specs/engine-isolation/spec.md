## ADDED Requirements

### Requirement: EngineService carries the target model level

`duq.engine.v2.RunStart` SHALL include `string level = 6;` (`""` treated as `"default"`). `duq engine` SHALL construct one engine instance per level (`default`, `cheap`, `strong`) of `DUQ_ENGINE` using its single credential and serve all three through `remote.NewLevelsServer`.

#### Scenario: Pipeline: Remote engine client routes calls by level
- **GIVEN** `remote.NewLevelClient(conn, models.Cheap)` connected over `bufconn` to `remote.NewLevelsServer`
- **WHEN** `Step` is called
- **THEN** `RunStart.level` is `"cheap"` and the `cheap` engine instance handles the request
