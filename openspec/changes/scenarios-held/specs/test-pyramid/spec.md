## ADDED Requirements

### Requirement: Every Pipeline scenario is held and every scenario title is unique
`test/specs` SHALL read `openspec/specs/*/spec.md`, all `*_test.go`, `.golangci.yaml`, and `.github/workflows/ci.yaml` without starting any process. A `Pipeline:` scenario is held by `func TestPipeline<Title>(`, `Pipeline_<Title>`, `// Pipeline: <title>`, or `# Pipeline: <title>` (compared by ASCII letters and digits, case-insensitively). It SHALL fail naming every unheld scenario with its file and line, and every duplicate title with both files and lines.

#### Scenario: Pipeline: Every Pipeline scenario is held by a test, linter rule, or workflow step
- **WHEN** `go test -short -race -count=1 ./test/specs/...` runs on the repository
- **THEN** it passes with no unheld `Pipeline:` scenario and no duplicate scenario title

#### Scenario: Pipeline: Held forms, unheld scenarios, and duplicates are verified on synthetic inputs
- **WHEN** the unit tests of `test/specs` run on synthetic files
- **THEN** all four held forms pass, an unheld scenario is named with its file and line, and a duplicate title is named with both files and lines
