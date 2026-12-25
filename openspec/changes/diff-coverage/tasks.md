## 1. Multi-language spec check (`test/specs`)

- [x] 1.1 Write failing unit tests in `test/specs/specs_test.go` for TypeScript (`web/*.test.ts`, `web/*.test.tsx`) and Python (`voice/tests/test_*.py`) `Pipeline:` markers and for duplicate scenario titles in open `openspec/changes/*/specs/*/spec.md` deltas
- [x] 1.2 Implement TypeScript/Python test scanning and open-change duplicate detection in `test/specs/specs_test.go` and verify `go test -short -race -count=1 ./test/specs/...` passes

## 2. Mini App, speech service, and diff-coverage pipeline gates

- [x] 2.1 Add `@vitest/coverage-v8` (`5.1.2`) to `web/package.json` and `web/package-lock.json`, configure LCOV V8 coverage in `web/vite.config.ts`, and verify `npm --prefix web test -- --coverage` produces `web/coverage/lcov.info`
- [x] 2.2 Update `sonar-project.properties` to ingest `coverage-web.lcov` and `coverage-voice.xml` and remove `web/**` and `voice/**` from `sonar.coverage.exclusions`
- [x] 2.3 Update `.github/workflows/ci.yaml` to produce and upload `coverage-web` and `coverage-voice`, download them in `analysis`, run `diff-cover --compare-branch="$BASE" --fail-under=80` across Go, web, and voice reports on pull requests and merge groups, and include them in `coverage-${{ env.TREE }}`

## 3. Local hooks and documentation

- [x] 3.1 Add `lefthook.yml` for `commit-msg` and `pre-commit` validation and update `AGENTS.md` repository table
- [x] 3.2 Run full local verification (`openspec validate --all --strict`, `go test -short -race -count=1 ./...`, `golangci-lint run`, `npm --prefix web test -- --coverage`, `uv --directory voice run pytest`, and local `diff-cover` dry-run)

## Production verification

- [ ] Verify the PR pipeline run finishes within the two-minute limit with `web`, `voice`, and `analysis` (`diff-cover` + SonarQube Cloud) green, merges to `master`, deploys to production within two minutes, and `/health` reports the deployed commit
