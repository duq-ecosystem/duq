The scenarios of this change are held by the linter, not by a unit test: each rule is proven by a probe, a file that
breaks it, seen reported and then removed without a commit.

## 1. The rule

- [x] 1.1 The forbidigo pattern and its message of D-1 in `.golangci.yaml`
- [x] 1.2 The exclusions of D-2: the programs' `outside.go`, the tests and their doubles; the field key `Transport`
  of an `http.Client`
- [x] 1.3 Run the linter on `master` with the rule and list what it refuses: `cmd/duq/engine.go`,
  `cmd/duq-node/node.go`, `internal/engine/mcpbridge/bridge.go`, `internal/node/host/readiness.go`

## 2. The moves

- [x] 2.1 `dialEngine` into `cmd/duq/outside.go`
- [x] 2.2 `cmd/duq-node/outside.go` with `dialCore`
- [x] 2.3 `adapter.Config.Listen`, set by `engineConfig`; `mcpbridge.Loopback(listen)`; the adapters `claude` and
  `antigravity` give it `cfg.Listen`
- [ ] 2.4 The readiness dial of `internal/node/host`, by the way the owner chooses in D-5

## 3. The proof

- [x] 3.1 `Pipeline: A connection opened outside outside.go fails the linter`: a probe in `cmd/duq` that uses names of
  every group of D-1, and one in `internal/engine/mcpbridge` (`net.ListenConfig`, `http.Transport`), are reported,
  each use once; removed
- [x] 3.2 `Pipeline: A client that wraps a given transport passes the linter`: the same probes' `http.Client{Transport:
  rt}` is not reported
- [x] 3.3 `Pipeline: A database that cannot be opened stops the core with its error` passes unchanged
- [ ] 3.4 The repository passes the linter, after 2.4

## 4. The documents

- [x] 4.1 `docs/architecture.md` `A-3`: the rule and what the linter cannot tell (D-3)
- [x] 4.2 `AGENTS.md`: `cmd/duq`, `cmd/duq-node`, `internal/engine/mcpbridge`
