## 1. Tests

- [ ] 1.1 `internal/secrets/postgres`: a value put is read back; the column `sealed` does not contain the value; a row
      copied under another name does not open; a store with another key fails with an error naming
      `DUQ_GATEWAY_STORE_KEY`; `Get` of an absent name is `ErrNotFound`; `Delete` of an absent name is no error (D-3)
- [ ] 1.2 `internal/gateway`: the tests of `accept` move from `internal/agent` and pass unchanged in meaning (D-5)
- [ ] 1.3 `internal/gateway` and `internal/channel/bus` over a real NATS: a send reaches the channel; a failed send
      returns its error; a draft answered later returns `channel.ErrDraftLater`; no gateway returns an error (D-6)
- [ ] 1.4 `test/e2e`: `duq-gateway` rejects an unknown argument, a missing variable, a store key that is not 64
      hexadecimal digits; `credential --status` exits 1 on an empty table, 0 after `credential`, 2 without a database;
      `credential` refuses an empty input; the gateway without a credential ends with the line of D-4
- [ ] 1.5 `internal/install`: the credential is taken from the existing `.env`, then from the environment, then asked;
      the written `.env` holds a store key of 64 hexadecimal digits and no credential variable; an existing store key
      is kept (D-10)
- [ ] 1.6 `test/compose`: the stack starts with four healthy services; the core's container has no `DUQ_TELEGRAM_*`
      and no `DUQ_GATEWAY_STORE_KEY` in its environment

## 2. Code

- [ ] 2.1 `proto/duq/channel/v1/channel.proto`, generated code, the subjects in `internal/bus` (D-6)
- [ ] 2.2 `internal/secrets`, `internal/secrets/postgres`, `0007_secrets.sql` (D-3, D-7)
- [ ] 2.3 `channel.Adapter.New` with the credential; the Telegram adapter without the token variable (D-4)
- [ ] 2.4 `internal/gateway`; `internal/agent` without `accept` and `receive`, on the narrower channel (D-5, D-6)
- [ ] 2.5 `internal/channel/bus` (D-6)
- [ ] 2.6 `cmd/duq-gateway`: run, `healthcheck`, `pair`, `credential` (D-1, D-2, D-8, D-9); `cmd/duq` without the
      channel adapter, the migration and `pair`
- [ ] 2.7 `Dockerfile`, `deploy/compose.yaml`, `deploy/.env.example` (D-1, D-2)
- [ ] 2.8 `internal/install` (D-10); `.golangci.yaml` (D-11)
- [ ] 2.9 `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`, `README.md`, `VERSION` and its notes

## 3. Checks

- [ ] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, `openspec validate --all --strict` green
- [ ] 3.2 Pull request, `ci` green on its head commit, merged by rebase

## 4. Production

- [ ] 4.1 `Deployment moves the bot token into the store`
- [ ] 4.2 `The owner is answered through the gateway`, `A stranger is answered by the gateway`
- [ ] 4.3 `The core holds no key of a channel`, `The store holds no readable token`
- [ ] 4.4 `A stopped gateway fails the turn and keeps the next message`
