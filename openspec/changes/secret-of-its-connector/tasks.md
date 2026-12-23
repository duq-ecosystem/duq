## 1. The port and its stores in memory

- [x] 1.1 `secretstest.Contract`: the case of "Pipeline: The secret of a connector that is not kept is refused",
  seen failing against `secretstest.Memory`; then `secrets.ErrNoConnector`, `Name.Of`, `Memory.Put`
- [x] 1.2 `connectorstest.Contract`, given the two stores of one database: the cases of "Pipeline: The store of
  connectors keeps its contract in memory" about a secret, seen failing; then `connectorstest.Store.Secrets` and
  `Remove`

## 2. The manager makes one request per fact

- [x] 2.1 Test "Pipeline: A removal that fails removes nothing", seen failing; then D-4: `Manager.Remove` and the
  undoing of a failed sign-in call `Store.Remove`; `vault.remove` goes
- [x] 2.2 Test "Pipeline: A renewal under way at a removal keeps no grant" as the delta words it, seen failing; then
  D-4 and D-5: `put`, `grants.Renew`; the lock around a write goes
- [x] 2.3 The test of "Pipeline: A store that fails while a failed connection is undone is the request's error" is
  worded for the store of connectors; the tests of a removal that fails at the secrets and of one the next
  finishes go with the words of their requirement

## 3. Postgres

- [x] 3.1 `internal/migrations/0008_secrets_of_connectors.sql` and `Put` of `internal/secrets/postgres` (D-2, D-3,
  D-7)
- [x] 3.2 `test/integration`: both contract suites on Postgres ("Pipeline: The stores of connectors and of secrets
  keep their contracts on Postgres"), and "Pipeline: The migration keeps the secrets of the kept connectors and no
  other"

## 4. Checks

- [x] 4.1 `AGENTS.md` and `.golangci.yaml`
- [x] 4.2 `go build ./... && go vet ./...`, the linter, `go test -short -race -count=1 ./...`,
  `go test -race -count=1 ./test/integration/...`, `openspec validate --all --strict`
- [x] 4.3 The jobs `check`, `image` and `analysis` of the pull request are green, and the merge queue merges it

## 5. Production

- [x] 5.1 "The owner removes a server and connects it again after its secrets go with it": seen on production on
  23.12, version 0.3.5.4, with the server `ai.bowmark/bowmark`, which asks for a key and takes any word; its key was
  kept before a restart of the core, not before the deployment of this change, which was over
- [ ] 5.2 Archive the change: `openspec-archive-change`, after the changes it builds on
