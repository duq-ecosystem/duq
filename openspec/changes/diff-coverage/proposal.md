# Proposal

## Why

The pipeline currently feeds only Go coverage to SonarQube Cloud while excluding `web/**` and `voice/**` in `sonar-project.properties`, and SonarQube's default `Sonar way` gate skips new-code coverage checks on pull requests smaller than 20 lines. In addition, `test/specs` scans only `*_test.go` (ignoring `web/` TypeScript tests, `voice/` Python tests, and duplicate titles in open change deltas), and local git hooks lack a tracked `lefthook.yml` enforcing commit conventions, OpenSpec validity, and spec checks before commit. As a result, coding agents can introduce untested code or unlinked scenarios without immediate local or CI rejection.

## What Changes

- Enable V8 LCOV coverage in `web/` (`@vitest/coverage-v8`) and Cobertura XML coverage in `voice/` (`pytest-cov`) during CI, normalized to repository-root paths and uploaded as `coverage-web` and `coverage-voice` artifacts.
- Feed `coverage-web.lcov` and `coverage-voice.xml` into SonarQube Cloud in `sonar-project.properties` and remove `web/**` and `voice/**` from `sonar.coverage.exclusions`.
- Run `diff-cover` in the `analysis` job of `.github/workflows/ci.yaml` on pull requests and merge groups across Go, Mini App, and speech service coverage reports against `$BASE` (`--fail-under=80`), failing even sub-20-line pull requests when changed logic is untested.
- Extend `test/specs` to check duplicate scenario titles across open `openspec/changes/*/specs/*/spec.md` deltas as well as `openspec/specs/*/spec.md`, and to recognize `Pipeline:` scenario markers in `web/**/*.test.ts`, `web/**/*.test.tsx`, and `voice/tests/test_*.py`.
- Add `lefthook.yml` configuring local `commit-msg` and `pre-commit` checks (`Co-Authored-By` trailer, `commitlint`, `openspec validate --all --strict`, `test/specs`, and changed-part checks).
- Nothing is stored in Postgres; deliberately absent are custom TDD/SDD daemon processes in the repository and any second GitHub Actions workflow file.

## Capabilities

### New Capabilities

### Modified Capabilities

- `test-pyramid`: multi-language `Pipeline:` scenario holding (`Go`, `TypeScript`, `Python`) with open-delta duplicate detection, full Go/web/voice SonarQube coverage and `diff-cover` diff-coverage enforcement in CI within the two-minute limit, and tracked `lefthook.yml` local git hooks.

## Impact

`.github/workflows/ci.yaml`, `sonar-project.properties`, `web/package.json`, `web/package-lock.json`, `web/vite.config.ts`, `test/specs/specs_test.go`, `lefthook.yml`, and `AGENTS.md`. All CI jobs remain well under the two-minute deadline.
