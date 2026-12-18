# Tasks

Every task that writes code goes by the cycle of `AGENTS.md`, one scenario at a time: one test, seen to fail for the
reason expected, then only the code that makes it pass. A task names its scenarios; it is done when its command is
green. The unit tests follow the rule of `test-pyramid`.

## 1. The store

- [x] 1.1 The sealing in `internal/secrets/postgres` (D-1): a sealed value opens with its key and its name; it does
      not open under another name; it does not open with another key, and the error names `DUQ_STORE_KEY`; two
      sealings of one value differ; a key that is not 64 hexadecimal digits is refused. Verified by
      `go test ./internal/secrets/...`
- [x] 1.2 `internal/secrets/secretstest` (D-1): the contract suite of `Get`, `Put`, `Delete` and `ErrNotFound`, one
      scenario at a time, against the in-memory store. Verified by `go test ./internal/secrets/...`
- [ ] 1.3 `0001_schema.sql` in place of the six migrations, and the adapter (D-1, D-3): in `test/integration` the contract suite runs against the
      adapter, the column `sealed` does not contain the value, and the migrated database has no table
      `credentials`. Verified by the pipeline's `go test ./test/integration/`

## 2. The keys in the store

- [ ] 2.1 `channel.Adapter.New` takes the credential, and the Telegram adapter reads no token variable (D-4): the
      adapter's tests of its variables without the token; a channel built with a credential uses it. Verified by
      `go test ./internal/channel/...`
- [ ] 2.2 The engine's credentials on the store (D-6), on `secretstest`: `Save` then `Load`; `Load` of nothing
      reports that nothing is kept; `Remove`; another row is untouched; removal of `internal/credentials/postgres`.
      Verified by `go test ./cmd/duq/ ./internal/secrets/...`

## 3. The program

- [ ] 3.1 `cmd/duq` (D-2, D-4): a missing `DUQ_STORE_KEY` is named; a key of a wrong form is refused; a store
      without the channel's credential stops the core with its line. Verified by `go test ./cmd/duq/`
- [ ] 3.2 `duq credential` (D-5), on `secretstest` and a channel of the test: the value of standard input is kept;
      an empty input is refused; `--status` exits with 0, with 1 for no credential, with 1 for a refused one, and
      with 2; an extra argument is refused. Verified by `go test ./cmd/duq/`

## 4. The stack and the installer

- [ ] 4.1 `deploy/compose.yaml`, `deploy/.env.example` (D-2): a test of the embedded files: `.env.example` has
      `DUQ_STORE_KEY` and no `DUQ_TELEGRAM_BOT_TOKEN`; the service `duq` is given the key and no token. Verified by
      `go test ./deploy/`
- [ ] 4.2 `internal/install` (D-2, D-7): the store key is generated once and kept; the credential is taken from the
      environment, then asked, and handed to `duq credential`; it is not asked when the status is 0; the written
      `.env` holds no credential. Verified by `go test ./internal/install/...`
- [ ] 4.3 `.golangci.yaml` (D-8). Verified by `go tool -modfile=tools/deps/go.mod golangci-lint run`
- [ ] 4.4 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`. Verified by
      `openspec validate --all --strict` and by reading the table of `AGENTS.md` against the tree

## 5. Checks

- [ ] 5.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 5.2 Pull request, `ci` green on its head commit, merged by rebase

## 6. Production

- [ ] 6.1 `A clean installation keeps the bot token in the store`, `A clean installation keeps the engine's key in
      the store`, observed on the production installation and in Telegram
- [ ] 6.2 `The store holds no readable token`, observed in the table with `psql`
