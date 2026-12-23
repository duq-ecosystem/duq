## ADDED Requirements

### Requirement: Claude runtime adapter isolates per-slot MCP configuration

When `adapter.Config.Slot` is non-empty, `internal/engine/claude` SHALL store the step's MCP bridge configuration at `<Dir>/claude/mcp-<Slot>.json` instead of `<Dir>/claude/mcp.json` so concurrent `claude` steps on different slots do not race on the same file.

#### Scenario: Pipeline: Non-default slot writes mcp-cheap.json
- **GIVEN** `claude` adapter with `Slot="cheap"` and offered tools
- **WHEN** `Step` runs
- **THEN** it writes `<Dir>/claude/mcp-cheap.json` and passes `--mcp-config <Dir>/claude/mcp-cheap.json`
