## Decisions

- **D-1** `cmd/duq/outside.go`: the dialer's `Control` is `ssrf.New(ssrf.WithAnyPort()).Safe`; the function
  `public` is gone. The error text the owner reads of a refused address (`... is not a public address`) is kept by
  wrapping the library's error where the present text is built; if the present text comes from `public` alone, the
  wrapper is at the dialer.
- **D-2** `cmd/duq/engine.go`: `grpc.NewServer(grpc.WaitForHandlers(true))`.
- **D-3** `internal/agent`: where a step's reply becomes the turn's answer, a text that `strings.TrimSpace` leaves
  empty, in a reply without tool parts, is `engine.ErrNoText`. The checks of `native/wire.go`,
  `claude/process.go` and `antigravity/runtime.go` that return `engine.ErrNoText` are removed; an adapter that
  needs the check for another decision of its own (the Antigravity adapter's reading of a failure) keeps that
  decision and reports if it cannot be told apart. The reply of the summarising step is held to the same rule.
- **D-4** depguard allows `code.dny.dev/ssrf` in `cmd/duq` only.
