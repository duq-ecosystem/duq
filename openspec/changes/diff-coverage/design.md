# Design

## Overview

All enforcement uses standard, off-the-shelf tools wired into the existing single pipeline `.github/workflows/ci.yaml`, `sonar-project.properties`, `test/specs`, and `lefthook.yml`, adding zero runtime overhead to the critical path of the two-minute CI budget.

## Mechanisms

### D-1: Mini App (`web/`) and Speech Service (`voice/`) Coverage Reports

- **Mini App (`web`)**: `@vitest/coverage-v8` (`5.1.2`, matching `vitest` `5.1.2`) is added to `web/package.json` `devDependencies` and configured in `web/vite.config.ts` (`provider: 'v8'`, `reporter: ['text', 'lcovonly']`, `reportsDirectory: './coverage'`, `include: ['src/**/*.{ts,tsx}']`, `exclude: ['src/gen/**', 'src/**/*.test.{ts,tsx}', 'src/main.tsx']`). In `.github/workflows/ci.yaml` (`web` job), `npm --prefix web test -- --coverage` produces `web/coverage/lcov.info`, `sed` normalizes `SF:` entries to `SF:web/src/...`, and `actions/upload-artifact` uploads `coverage-web.lcov` as `coverage-web`. The `web` job currently takes ~12s; V8 coverage adds ~2s.
- **Speech service (`voice`)**: In `.github/workflows/ci.yaml` (`voice` job), `pytest` runs with `--with pytest-cov==6.0.0 --cov=src/duq_voice --cov-report=xml:../coverage-voice.xml` (leaving `voice/pyproject.toml` and `voice/uv.lock` unchanged so the Docker image `voice-venv` cache hash stays warm), and `sed` normalizes `<source>` to `.` and `filename="..."` to `voice/src/duq_voice/...`. `actions/upload-artifact` uploads `coverage-voice.xml` as `coverage-voice`. The `voice` job currently takes ~39s; `pytest-cov` adds <2s.

### D-2: SonarQube Cloud and `diff-cover` Gate in `analysis`

- In `.github/workflows/ci.yaml` (`analysis` job):
  - `remaining` waits for `unit-1 unit-2 unit-3 integration web voice`. Because `web` (~14s) and `voice` (~41s) finish before `integration` (~49s), waiting for them adds 0s to wall-clock time.
  - `pip install --quiet --disable-pip-version-check diff-cover==9.2.0` runs in the background while waiting for sibling coverage artifacts.
  - On `pull_request` and `merge_group`, the Go coverage profiles (`coverage-unit-*.out`, `coverage-integration.out`) are converted to LCOV (`coverage-go.lcov`) by an `awk` pass that maps `github.com/duq-ecosystem/duq/` paths to repository-relative paths and emits `DA:<line>,<hits>` for executable source lines (skipping blank lines, `//` comment lines, and standalone closing braces).
  - `diff-cover coverage-go.lcov coverage-web.lcov coverage-voice.xml --compare-branch="$BASE" --exclude "internal/gen/*" "web/src/gen/*" "voice/src/duq_voice/gen/*" "cmd/*/main.go" "cmd/*/outside.go" "web/src/main.tsx" "web/vite.config.ts" --fail-under=80` runs before SonarQube analysis and fails the job if changed executable lines fall below 80% coverage, even on pull requests with fewer than 20 changed lines or fork pull requests without `SONAR_TOKEN`.
  - `Keep the coverage` uploads `coverage-*.out`, `coverage-web.lcov`, and `coverage-voice.xml` in `coverage-${{ env.TREE }}` so `push` runs on `master` hand all three languages' coverage to SonarQube Cloud.
- In `sonar-project.properties`:
  - `sonar.javascript.lcov.reportPaths=coverage-web.lcov`
  - `sonar.python.coverage.reportPaths=coverage-voice.xml`
  - `sonar.coverage.exclusions=commitlint.config.mjs,web/vite.config.ts,web/src/main.tsx` (removing the blanket `web/**,voice/**` exclusions).

### D-3: Multi-Language `test/specs` and Open-Delta Duplicate Detection

- `test/specs/specs_test.go` is extended to:
  1. Scan open (incomplete) changes under `openspec/changes/*/specs/*/spec.md` for duplicate scenario titles against `openspec/specs/*/spec.md` and other changes immediately, while continuing to enforce unheld `Pipeline:` scenarios on `openspec/specs/*/spec.md` and changes whose code tasks are complete.
  2. Scan `web/**/*.test.ts` and `web/**/*.test.tsx` for `// Pipeline: <title>` and `"Pipeline_<Title>"` / `'Pipeline_<Title>'` / `` `Pipeline_<Title>` ``, and scan `voice/tests/test_*.py` for `# Pipeline: <title>`, `def test_pipeline_<title>(`, and `"Pipeline_<Title>"` / `'Pipeline_<Title>'`.

### D-4: Tracked Local Git Hooks via `lefthook.yml`

- `lefthook.yml` at the repository root defines:
  - `commit-msg`: checks the required `Co-Authored-By` trailer and runs `commitlint --edit {1}`.
  - `pre-commit` (`parallel: true`): runs `openspec validate --all --strict` when `openspec/**` changes, `go test -short ./test/specs/...` when `openspec/**`, `test/specs/**`, or test files change, `go tool -modfile=tools/deps/go.mod golangci-lint run --new-from-rev=HEAD` on staged Go changes, `npm --prefix web test` on `web/**` changes, and `uv --directory voice run ruff check` + `pytest -q` on `voice/**` changes.
