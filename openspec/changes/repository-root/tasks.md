## 1. Moves

- [x] 1.1 `git mv` `compose.yaml`, `.env.example`, `embed.go` to `deploy/`; the package becomes `deploy`; `internal/install` imports it
- [x] 1.2 `git mv` `install.sh` to `scripts/install.sh`; its usage comment names the new URL
- [x] 1.3 `git mv` `buf.yaml`, `buf.gen.yaml` to `proto/`; `proto/buf.yaml` loses `modules`; regeneration leaves `internal/gen` unchanged

## 2. Consequences

- [x] 2.1 `deploy/deploy.sh` runs `./scripts/install.sh`; `.gitignore` names `/compose.yaml`
- [x] 2.2 `.golangci.yaml`: the rule `deploy` replaces `root`; `internal/install` may import `deploy`
- [x] 2.3 `.github/workflows/ci.yaml`: paths of `.env.example` and `compose.yaml`; Buf commands on `proto`; the breaking check skipped only without `proto` at the base
- [x] 2.4 Tests: `internal/agent`, `test/compose`, `test/e2e` find `deploy/` and `scripts/install.sh`; the e2e helper is `runDeploy`
- [x] 2.5 Documents: `AGENTS.md`, `README.md`, `CONTRIBUTING.md`, `docs/architecture.md`

## 3. Verification

- [x] 3.1 Build, vet, linter, Buf lint and regeneration, image build, all tests, OpenSpec validation; `scripts/install.sh` refusals; the root holds only the files named in the proposal
