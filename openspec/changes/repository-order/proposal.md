## Why

The repository is public and is read by people who have never seen it. A review of the tree found files that live
far from the code they belong to, configuration that names things that no longer exist, documents that disagree with
the code, and a map of the repository that lists identifiers instead of saying what each place holds. None of it
changes what Duq does; all of it makes the repository harder to read and easier to break.

## What Changes

- `models.json` moves from the root to `internal/models/models.json`. The package `models` embeds it and reads it
  with `Load`; the root package `duq` no longer carries it. The check of the table against the registered engine
  adapters moves from `test/models` into `internal/models` as its own test.
- `.golangci.yml` becomes `.golangci.yaml`, the extension every other YAML file of the repository uses. Its path
  exclusion of `internal/gen/` is removed: the linter already leaves generated files alone.
- `buf.yaml` no longer names `proto/duq/node/v1/turn.proto` under `FILE_NO_DELETE`: no commit the breaking check
  compares against holds that file.
- `docs/architecture.md`: `A-2` says where the adapter of a store that a port declares lives
  (`internal/credentials/postgres` implements `engine.Credentials`); `A-3` lists `internal/credentials/postgres`
  among the packages that use `pgx` and says that `internal/models` imports the standard library only, as the linter
  already enforces.
- `docs/capabilities.md` loses its `DRAFT` mark, and the capabilities done without an order number get the numbers
  of the order in which they were done: `context-compaction` 4, `engine-native` 5, `engine-claude` 6.
- `AGENTS.md`: every row of the repository map is checked against the tree; rows describe what a place holds rather
  than list its identifiers; files an agent edits and that had no row get one.
- `CONTRIBUTING.md` and `SECURITY.md` are added at the root, the community files GitHub expects of a public
  project: how an outside person reports a problem and proposes a change, taken from the workflow and boundaries of
  `AGENTS.md`; which version is supported and how a vulnerability is reported privately. `AGENTS.md` maps both and
  `README.md` sends contributors to `CONTRIBUTING.md`.
- `openspec/config.yaml` keeps only what is used: the commented examples of `openspec init` go.
- Tests: `test/compose` reads `.env.example` from the embedded text, as `test/e2e` does, instead of from disk; the
  files of `test/e2e` that test one program carry its prefix (`core_install_test.go`, `node_install_test.go`,
  `core_env_test.go`, `core_healthcheck_test.go`, `core_login_test.go`).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement names a path or a fact this change moves: `models.json` stays the one file that names a model,
and a retired message is still named in `buf.yaml` under `FILE_NO_DELETE` until no base commit holds it.

## Impact

- Code: `internal/models`, `embed.go`, `cmd/duq` (reads the table with `models.Load`).
- Tests: `internal/models`, `test/compose`, `test/e2e` (file names only).
- Configuration: `.golangci.yaml`, `buf.yaml`, `openspec/config.yaml`.
- Documents: `AGENTS.md`, `README.md`, `CONTRIBUTING.md`, `SECURITY.md`, `docs/architecture.md`,
  `docs/capabilities.md`.
- Nothing new is stored. No dependency, process, table or mechanism is added.

## Deliberately not changed

- The ports declared without an adapter (`internal/memory`, `internal/tools`, `internal/tasks`) stay: removing them is
  the owner's decision.
- `install.sh`, `compose.yaml`, `.env.example`, `embed.go`, `buf.yaml` and `buf.gen.yaml` stay at the root: the
  installer, Docker Compose and Buf look for them there.
- The pipeline (`.github/`), `Dockerfile` and `.dockerignore` are not touched by this change.
