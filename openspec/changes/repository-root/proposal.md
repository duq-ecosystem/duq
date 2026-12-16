## Why

The owner looked at the repository root and called it a dump: next to the files every Go repository and every public
project keeps at the top lay the stack, the example configuration, the package that embeds them, the install script
and the Buf configuration. A reader of the root should see only what conventionally must be there; everything else
lives in the directory of the thing it belongs to.

## What Changes

- `compose.yaml`, `.env.example` and `embed.go` move to `deploy/`, beside `deploy/deploy.sh`. The package that embeds
  the first two moves with them, because `go:embed` cannot reach a parent directory: the root package `duq` becomes
  the package `deploy` (`github.com/duq-ecosystem/duq/deploy`), named by its directory as Go names packages.
  `internal/install` imports it for `deploy.Compose` and `deploy.EnvExample`.
- `install.sh` moves to `scripts/install.sh`.
- `buf.yaml` and `buf.gen.yaml` move to `proto/`. `proto/buf.yaml` is the configuration of the module `proto` itself,
  so it lists no module paths; the generated code stays in `internal/gen`, byte for byte.
- **The install URL changes** from `https://raw.githubusercontent.com/duq-ecosystem/duq/master/install.sh` to
  `https://raw.githubusercontent.com/duq-ecosystem/duq/master/scripts/install.sh`. The URL is public: once this change
  is on `master` the old one answers 404. `README.md` is the only place a user takes the install command from, and it
  states the new URL. No file is left at the old path.
- The commands follow the files: `buf lint proto`, `buf generate proto --template proto/buf.gen.yaml`, the breaking
  check `buf breaking proto --against ".git#ref=<base>,subdir=proto"`, and
  `docker compose --file deploy/compose.yaml --env-file .env up -d --wait` for a stack run from a checkout.
- The pipeline skips the breaking check only when the base commit has no directory `proto`, instead of no root
  `buf.yaml`: the old condition would skip the check on every push after this one.
- `deploy/deploy.sh` runs `./scripts/install.sh`. The install directory on a server keeps its layout: `duq install`
  writes `compose.yaml` and `.env` there as before. The production checkout is that install directory, so
  `.gitignore` names `/compose.yaml`, as it already names `.env` and `/duq`: a file the installer writes into the
  checkout is not part of it.
- Linter: the import rule of the root package (`**/embed.go`) becomes the rule of the package `deploy`, standard
  library only; `internal/install` may import `github.com/duq-ecosystem/duq/deploy` instead of the root package.
- Tests: `test/compose`, `test/e2e` and `internal/agent` run `docker compose` in `deploy/` and read
  `scripts/install.sh`; the e2e helper `deploy` is renamed `runDeploy`, since the package now imports `deploy`.
- Documents: `AGENTS.md` (map and commands), `README.md`, `CONTRIBUTING.md`, `docs/architecture.md` (`A-3`, `A-9`,
  `A-10`).

The root afterwards holds `go.mod`, `go.sum`, `README.md`, `LICENSE`, `AGENTS.md`, `CONTRIBUTING.md`, `SECURITY.md`,
`Dockerfile`, `.dockerignore`, `.gitignore`, `.golangci.yaml` and the directories.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `install`: the install script is `scripts/install.sh`, and the example configuration it is compared with is
  `deploy/.env.example`.
- `foundation`: the Buf configuration is in `proto/`; the breaking check is skipped only when the base commit has no
  directory `proto`.

## Impact

- Code: `deploy` (was the root package), `internal/install`.
- Tests: `internal/agent`, `test/compose`, `test/e2e`.
- Configuration: `.golangci.yaml`, `.gitignore`, `proto/buf.yaml`, `.github/workflows/ci.yaml`.
- Scripts: `deploy/deploy.sh`, `scripts/install.sh`.
- Documents: `AGENTS.md`, `README.md`, `CONTRIBUTING.md`, `docs/architecture.md`.
- Nothing is stored. No dependency, process, table or mechanism is added.

## Deliberately not changed

- The layout of an install directory: `compose.yaml` and `.env` side by side, written by `duq install`.
- `Dockerfile`, `.dockerignore` and `build/ci/`: none of them names a moved file.
- The change `repository-order` says these files stay at the root; the owner's later decision replaces that. Its
  artifacts are its own record and are not edited here.
- A redirect at the old install URL: there is none.
