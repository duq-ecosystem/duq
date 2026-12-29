## 1. Specification & Tests (TDD)

- [x] 1.1 Write failing unit tests in `internal/telemetry` and `cmd/duq` covering `Pipeline: Rolling-window token watchdog emits exponential alerts without self-triggering loops and resets after window expiry`.

## 2. Implementation & Verification

- [x] 2.1 Implement `internal/telemetry/watchdog.go`, hook `tracedEngine.Step` in `internal/telemetry/wrap.go`, and wire `Collector.SetTokenAlert` to `server.notifyTokenAlert` in `cmd/duq/core.go`.
- [x] 2.2 Run `openspec validate --all --strict`, `go test -race ./test/specs ./internal/telemetry ./cmd/duq`, `golangci-lint run`, `govulncheck`, and `gitleaks`.
