## 1. Tests

Unit tests by the rule of `test-pyramid`, each written before its code and seen to fail; the last item is the
integration test of this change.

- [ ] 1.1 The sealing: the three sealing scenarios; a key that is not 64 hexadecimal digits is refused (D-3)
- [ ] 1.2 `secretstest`: the in-memory store and the contract suite of `Get`, `Put`, `Delete` and `ErrNotFound`
- [ ] 1.3 `internal/gateway`: the tests of `accept` move from `internal/agent`, on `identitytest` and `inboxtest`
      (D-5); the responders of send and draft on a channel of the test, called with a request and returning the
      reply (D-6)
- [ ] 1.4 `internal/channel/bus`: on an injected request function: a reply, a reply with `Duq-Error`, `later`, and
      the bus's error of no responders (D-6)
- [ ] 1.5 `cmd/duq-gateway`, by its function: an unknown argument, a missing variable, a store key of a wrong form;
      `credential --status` 1, 0 and 2 on the in-memory store; `credential` refusing an empty input; opening the
      channel without a credential; the health handler (D-2, D-4, D-8, D-9)
- [ ] 1.6 `internal/install`: the credential is taken from the existing `.env`, then from the environment, then
      asked; the written `.env` holds a store key of 64 hexadecimal digits and no credential variable; an existing
      store key is kept (D-10)
- [ ] 1.7 `deploy`: the embedded `compose.yaml`, parsed with `go.yaml.in/yaml/v3`: the services, `depends_on` of
      `duq`, and which service names which variable
- [ ] 1.8 Integration: `test/integration` runs the contract suite of `secretstest` against `internal/secrets/postgres`
      and checks that the column `sealed` does not contain the value; `test/compose`: the stack starts with four
      healthy services and the core starts after the gateway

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
