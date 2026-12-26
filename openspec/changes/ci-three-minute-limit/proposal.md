# Raise CI/CD time limit to three minutes and optimize pipeline

## Why

GitHub Actions runner startup variance (up to 45-55 seconds on `ubuntu-latest`) plus SonarQube Cloud scanning and full mutation sweeps repeatedly pushed runs into the strict 120-second wall-clock cutoff, causing spurious timeouts on pushes to `master` and scheduled mutation runs even when no check failed.

## What Changes

- Raise the strict CI/CD wall-clock limit in `.github/workflows/ci.yaml`, `AGENTS.md`, `docs/architecture.md`, and `openspec/specs/foundation/spec.md` from two minutes (120 s, deadline armed at +117 s) to three minutes (180 s, deadline armed at +177 s), updating `timeout-minutes` to `3` across all jobs.
- Optimize CI/CD execution without weakening or removing any check:
  - Parallelize independent read-only checks (`golangci-lint`, `govulncheck`, `gitleaks`) with npm tool installation (`@fission-ai/openspec`, `@commitlint/cli`, and `web` dependencies) in the `check` job, then run `commitlint` and `openspec validate` alongside `buf` message contract checks.
  - Cache the `uv` binary in `~/image/uv-bin/uv` during `compile (image)` so `voice`, `mutation-diff`, and `mutation` voice shards skip pulling and extracting the `uv` Docker image on every run.
  - Push directly to the registry via `docker buildx bake` (`output = ["type=registry"]`) with all target tags in `release` (`Publish`), avoiding local daemon unpacking, a separate `docker push`, and a separate `imagetools create` round-trip for `:edge`.
  - Parallelize tool warm-ups in `compile (check)` and binary builds in `compile (image)`, and tighten `analysis` compose-wait polling from 2 s to 1 s.

## Impact

- `.github/workflows/ci.yaml`
- `AGENTS.md`
- `docs/architecture.md`
- `openspec/specs/foundation/spec.md`
