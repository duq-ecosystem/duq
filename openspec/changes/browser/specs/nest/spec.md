## ADDED Requirements

### Requirement: Server browser operations over nest
`internal/nest` SHALL define the 3-method `nest.Browser` interface (`BrowserTabs`, `BrowserSnapshot`, `BrowserAct`, `A-4`), served over `duq.nest.v1.NestService` by `internal/nest/daemon` and `internal/nest/host` using `github.com/duq-ecosystem/cua/browser` against the server host's headless browser with a persistent profile directory.

#### Scenario: Pipeline: Nest link and daemon serve BrowserTabs, BrowserSnapshot, and BrowserAct
- **GIVEN** `nestlink.Link` and `nestdaemon.Run` connected in one process with a configured browser runner
- **WHEN** `BrowserTabs`, `BrowserSnapshot`, and `BrowserAct` are called through `nest.Browser`
- **THEN** the calls traverse the reverse tunnel and return the tabs, `@e1..@eN` snapshot, optional Set-of-Marks JPEG bytes, and batched action result
