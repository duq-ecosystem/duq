## Tasks

- [x] 1. Raise the CI/CD deadline and `timeout-minutes` from 2 to 3 minutes across `.github/workflows/ci.yaml`, `AGENTS.md`, and `docs/architecture.md`
- [x] 2. Parallelize `check` (tools + lint + govulncheck + gitleaks, then commitlint + openspec + buf), cache `uv` binary in `compile (image)` for voice jobs, push directly to registry in `release`, and parallelize `compile` warm-ups
- [x] 3. Validate specs (`openspec validate --all --strict`, `go test ./test/specs/...`) and verify green PR and `master` deploy timings
