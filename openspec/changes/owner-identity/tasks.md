## 1. Identity

- [x] 1.1 Tests against Postgres (one container for the package, a database per test): the first pairing creates the
  owner; pairing again in a channel replaces the account; pairing the same account again keeps one; an unknown
  account resolves to nobody; no owner in an empty database; the database refuses a second owner
- [x] 1.2 Migration `0004_users.sql`; the port `internal/identity`; the adapter `internal/identity/postgres`
- [x] 1.3 `.golangci.yaml`: the port among the ports, the adapter's rule, `pgx` allowed in the adapter, the port allowed
  in `internal/agent`; `AGENTS.md` rows; `docs/architecture.md` `A-2`, `A-3`, `A-10` and the new rule

## 2. Channel

- [x] 2.1 Unit tests: a Telegram text carries the code only as `/start <code>` or itself; the link names the bot and
  the code; a message without text of any private sender gets the fixed reply
- [x] 2.2 The port: `Owner()` removed, `Inbound.Sender`, the interface `Pairing` with `Peer`
- [x] 2.3 Telegram: `Receive` without the owner filter and with `Sender`; `Link`; `Paired`; `Config.Owner` and
  `FirstSender` removed

## 3. Core

- [x] 3.1 Tests of the application against Postgres and NATS: a core without an owner does not start and writes
  nothing; the greeting of a core with an owner fails on an unreachable channel and writes nothing; a stranger's text
  fails with the error of the stranger's reply and leaves the inbox and the journal empty; the owner's text reaches the
  journal with the owner as `user`
- [x] 3.2 `agent.New` takes the identity; `Start` requires the owner and greets its accounts; the receiver resolves
  every message; `user` in `inbox.Input`, `duq.inbox.v1.Input` (field 5) and `input.received`
- [x] 3.3 `cmd/duq`: `DUQ_TELEGRAM_OWNER_ID` removed from the configuration; the identity adapter given to the agent

## 4. Pairing command

- [x] 4.1 Unit test: two codes have 8 characters of the alphabet and differ
- [x] 4.2 End-to-end tests against Postgres: `duq pair --status` exits with 1 and prints nothing without an owner;
  `duq pair --external-id 42` prints `Owner: 42`, after which `--status` exits with 0; `--status` with a closed
  database port exits with 2 and names `DUQ_POSTGRES_DSN`
- [x] 4.3 `duq pair`, `--status`, `--external-id`

## 5. Installer

- [x] 5.1 Unit test: the pairing command for an old `.env` with `DUQ_TELEGRAM_OWNER_ID=42`, `=0`, and without it
- [x] 5.2 The owner step after `.env` and before the sign-in; `owner`, `bot` and `keyOwner` removed
- [x] 5.3 `DUQ_TELEGRAM_OWNER_ID` removed from `.env.example`, `compose.yaml` and the end-to-end configuration;
  `README.md` describes the owner step

## 6. Map and checks

- [x] 6.1 `docs/capabilities.md`: `owner-identity`, order 7, `in-progress`
- [x] 6.2 `go build`, linter, `buf lint` and `buf generate`, tests, `openspec validate --all --strict`, `gitleaks`

## 7. Production

- [x] 7.1 Deploy onto the production installation, which has `DUQ_TELEGRAM_OWNER_ID`: the deployment succeeds without
  a terminal, the installer prints `Owner: <identifier>`, `.env` no longer holds the variable, no second greeting
- [x] 7.2 The owner's `hello` is answered; its `input.received` holds the owner's `id` of `users` as `user`
- [x] 7.3 A second Telegram account writes `hello`: it receives
  `This is a private assistant. It does not talk to strangers.`, and the journal holds nothing of it
- [x] 7.4 A clean installation on a test machine: the link with the code, a message without the code ignored,
  Start on the link pairs, `Owner: <name>`, the greeting reaches the paired person
- [x] 7.5 A second run of the install command prints nothing about the owner
- [x] 7.6 Ctrl-C while `duq pair` waits ends the install command with `duq: interrupted` and stores no owner
- [x] 7.7 A photo of a private sender gets `Only text messages are supported.`; a group message gets nothing
