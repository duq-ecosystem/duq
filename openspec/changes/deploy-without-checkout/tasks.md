## 1. Tests

- [x] 1.1 `test/e2e/core_deploy_test.go`: `duq deploy` with `id; reboot`, no argument, two hashes, 39 characters, 40
  uppercase characters and `-h` exits with 2 and standard error `duq: not a commit hash`; the program's directory is
  unchanged (D-1, D-7)
- [x] 1.2 `test/compose/deploy_test.go`: in a temporary install directory with the built `duq` and a `.env` whose
  `DUQ_IMAGE` is that of `deploy/.env.example`, `duq deploy` with 40 zeros exits with 1, the last line of standard
  error is `duq: docker pull --quiet <repository>:000…0: exit status 1`, and `.env` and `duq` are unchanged (D-3, D-7)

## 2. Code

- [x] 2.1 `cmd/duq/main.go`: `run` hands `deploy` its arguments without flag parsing (D-1)
- [x] 2.2 `cmd/duq/deploy.go`: the argument check, the install directory from `os.Executable` (D-1, D-2)
- [x] 2.3 `internal/install`: `Deploy` — read `.env`, image of the hash, `docker pull --quiet`, replace `duq` (D-4), run
  the new `duq install`, verify `/health` and `/nodes/<DUQ_NODE_NAME>` (D-3)
- [x] 2.4 Remove `deploy/deploy.sh` and `test/e2e/deploy_test.go` (D-7)
- [x] 2.5 `.github/workflows/ci.yaml`: the refusal probe expects `duq: not a commit hash` (D-5)
- [x] 2.6 `docs/architecture.md` A-9 and `AGENTS.md` (D-8)
- [x] 2.7 Void, its condition did not hold: `release-versions` (pull request 11) was merged after this change (pull
  request 17). When `release-versions` is merged before this change: `internal/version/VERSION` holds the next fix
  version (D-9)

## 3. Checks

- [ ] 3.1 Build, lint, Buf lint, image, tests, OpenSpec validation, govulncheck, gitleaks

## 4. Production migration and verification

- [ ] 4.1 The pipeline of the merge commit `M` publishes its image; its step `Deploy` fails at the probe (Migration
  Plan, step 1)
- [ ] 4.2 On the server: the install command with `DUQ_IMAGE=ghcr.io/duq-ecosystem/duq:M`, the sudoers rule and the
  forced command of D-6, `visudo -c`; when the install directory was a checkout, list and remove what the install
  command does not make (Migration Plan, steps 2–4)
- [ ] 4.3 Re-run the failed job of `M`: the probe sees `duq: not a commit hash` and the deployment is green; the
  install directory holds `compose.yaml`, `.env`, `duq`, `duq-node` only, each of `M` (scenarios "Pipeline: green
  push is deployed", "Pipeline: deployment key runs nothing but a deployment", "Deployment leaves the install
  directory on the commit")
- [ ] 4.4 The next push to `master` is deployed green with no step on the server (scenario "An installation by the
  install command is deployed")
- [ ] 4.5 The owner's message `hello` is answered after the deployment
