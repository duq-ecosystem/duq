## 1. Library

- [x] 1.1 Fork `charmbracelet/bubbletea` to `duq-ecosystem/bubbletea`; branch `fix-window-size-check-shutdown` from the
      tag `v2.4.1`
- [x] 1.2 `TestRunWaitsForWindowSizeRequest` fails under `-race` with the race of `checkResize`
- [x] 1.3 `eventLoop` registers the goroutine of `checkResize` in `p.handlers`; the test passes with `-count=200`, and
      `go test -race ./...` of the library passes
- [x] 1.4 Commit `c25cec3165d004a8df48e9efeafbf2260e5b8e5d` pushed; upstream pull request
      https://github.com/charmbracelet/bubbletea/pull/1938 opened

## 2. Dependency

- [x] 2.1 `go.mod`: `replace charm.land/bubbletea/v2 => github.com/duq-ecosystem/bubbletea/v2
      v2.4.2-0.20261217004728-c25cec3165d0`; `go mod tidy`; `tools/*/go.mod` unchanged
- [x] 2.2 The pseudo-version resolves through the default module proxy and checksum database

## 3. Verification

- [x] 3.1 `go test -race -count=400 -p 1 -timeout=40m -run 'TestCtrlC' ./internal/install/screen/` passes (400
      repetitions take about 15 minutes, beyond the default timeout of 10)
- [x] 3.2 Every check of `AGENTS.md` passes locally
- [x] 3.3 The pull request's run, with the CI environment image rebuilt for the new `go.sum`, is green
