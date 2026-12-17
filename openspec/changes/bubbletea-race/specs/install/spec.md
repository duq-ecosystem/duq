## ADDED Requirements

### Requirement: The styled dialogue leaves the terminal when it returns
When a question or a step of the styled dialogue returns, nothing the dialogue started SHALL still use the terminal, so
the caller may close the terminal as soon as it returns.

#### Scenario: Pipeline: Ctrl-C at the engine menu leaves the terminal
- **GIVEN** the styled engine menu on a terminal
- **WHEN** Ctrl-C is pressed and the terminal is closed as soon as the question returns
- **THEN** the race detector reports no data race in `go test -race -count=400 -timeout=40m -run 'TestCtrlC'` of
  `internal/install/screen`, and every pipeline run's tests under the race detector pass
