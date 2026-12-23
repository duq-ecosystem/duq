## Why

Every capability spec in `openspec/specs/*/spec.md` marks its automated checks as `Pipeline:` scenarios, but nothing in the pipeline verified that each `Pipeline:` scenario actually has a test, linter rule, or workflow step holding it, or that no two specs share a duplicate scenario title.

## What Changes

- Add `test/specs/specs_test.go`, a fast unit test that reads `openspec/specs/*/spec.md`, all `*_test.go` files, `.golangci.yaml`, and `.github/workflows/ci.yaml` without starting any process or container.
- Fail on any unheld `Pipeline:` scenario (naming its title, file, and line) and on any duplicate scenario title across all specs (naming both files and lines).
- Mark or cover all remaining unheld `Pipeline:` scenarios across the repository.

## Capabilities

### New Capabilities

### Modified Capabilities

- `test-pyramid`: every `Pipeline:` scenario is held by a test, linter rule, or workflow step, and scenario titles are unique across all specs.

## Impact

`test/specs/specs_test.go`, existing `*_test.go` files, `.golangci.yaml`, and `.github/workflows/ci.yaml`. Runs under `go test -short -race -count=1 ./...` in well under a second. No new dependencies.
