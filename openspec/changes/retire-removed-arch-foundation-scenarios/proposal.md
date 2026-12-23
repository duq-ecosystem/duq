## Why

Two requirements in `architecture` and `foundation` describe behaviour that earlier changes removed from the codebase:

1. `An unexpected frame ends a node's link` in `architecture` described the hand-rolled bidirectional frame stream between core and node, which was replaced by `grpctunnel` (`NodeService` RPCs in `proto/duq/node/v1`).
2. `Master builds the CI environment image of its merge groups` in `foundation` described `.github/workflows/environment.yaml` and `build/ci/Dockerfile` (`duq-ci` / `duq-ci-cache`), which `ci-two-minutes` removed when unifying CI/CD into `.github/workflows/ci.yaml`.

## What Changes

- **REMOVED** requirement `An unexpected frame ends a node's link` from `architecture`.
- **REMOVED** requirement `Master builds the CI environment image of its merge groups` from `foundation`.

## Capabilities

### Modified Capabilities

- `architecture`: remove obsolete frame-stream requirement replaced by `grpctunnel`.
- `foundation`: remove obsolete CI environment image requirement replaced by single-file `.github/workflows/ci.yaml`.

## Impact

- No code changes; aligns the specs with the current codebase.
