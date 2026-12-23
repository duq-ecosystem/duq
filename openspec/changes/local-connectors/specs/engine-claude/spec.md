## MODIFIED Requirements

### Requirement: The package internal/engine/process is what the adapters of a runtime share

`internal/engine/process` SHALL hold `Process`, a started runtime, which is a process of `internal/child` whose error
output and end are logged, and `Kept[R]`, the runtime kept between steps with its bridge. It SHALL import the standard
library, `internal/child`, `internal/engine`, `adapter`, `step`, `mcpbridge`, `internal/dialog` and `internal/tools`.
Only `internal/engine/claude` and `antigravity` SHALL import it.

#### Scenario: Pipeline: A step that fails after its context ended returns the context's error
- **GIVEN** a kept runtime whose `Run` has a time limit on the fake clock and whose stop returns an error
- **WHEN** the caller's context ends first, and in another run the time limit ends first
- **THEN** the first returns the context's error and the second `engine.ErrTimeout`, each joined with the stop's error
