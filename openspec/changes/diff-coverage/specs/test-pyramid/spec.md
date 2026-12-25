## MODIFIED Requirements

### Requirement: Every Pipeline scenario is held and every scenario title is unique
`test/specs` SHALL scan specs and change deltas, Go (`*_test.go`), Mini App (`web/**/*.test.ts*`), and speech (`voice/tests/test_*.py`) tests, `.golangci.yaml`, and `.github/workflows/ci.yaml` in process. A `Pipeline:` scenario is held by `func TestPipeline<Title>(`, `def test_pipeline_<title>(`, `Pipeline_<Title>`, `// Pipeline: <title>`, or `# Pipeline: <title>`. It SHALL fail naming every unheld scenario and every duplicate title (open `ADDED` deltas included) with file and line.

#### Scenario: Pipeline: Every Pipeline scenario is held by a test, linter rule, or workflow step
- **WHEN** `go test -short -race -count=1 ./test/specs/...` runs on the repository
- **THEN** it passes with no unheld `Pipeline:` scenario and no duplicate scenario title

#### Scenario: Pipeline: Held forms, unheld scenarios, and duplicates are verified on synthetic inputs
- **WHEN** the unit tests of `test/specs` run on synthetic files including Go, TypeScript, and Python tests and an open change delta
- **THEN** all held forms across Go, TypeScript, Python, linter, and workflow files pass, an unheld scenario is named with its file and line, and a duplicate title in an open or completed change is named with both files and lines

## ADDED Requirements

### Requirement: Changed code across Go, Mini App, and speech service is covered by tests
The pipeline SHALL collect coverage for Go, the Mini App (`coverage-web.lcov`), and the speech service (`coverage-voice.xml`), pass all three to SonarQube Cloud without excluding `web/**` or `voice/**`, and run `diff-cover` against `$BASE` with `--fail-under=80` on every pull request and merge group. `lefthook.yml` SHALL configure local `commit-msg` and `pre-commit` hooks for commitlint, OpenSpec validation, `test/specs`, and changed-part checks.

#### Scenario: Pipeline: Diff coverage checks Go, Mini App, and speech service changes
- **WHEN** the `analysis` job runs on a pull request or merge group
- **THEN** it downloads Go, `coverage-web`, and `coverage-voice` artifacts and runs `diff-cover` against `$BASE` with `--fail-under=80` before SonarQube analysis
