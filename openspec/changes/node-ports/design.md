## Structure

No package, table, variable or library is added or removed; no import rule changes: `internal/node` still reaches
nothing of the machine, and `cmd/duq-node` alone imports `internal/node/host`.

- **`node.Service`** holds `switchEngine func(ctx context.Context, engine string) error` and
  `tellReady func(ctx context.Context) error`, given to `NewService` after the log. `Accepted` calls `tellReady`
  once, at the first accepted tunnel, and `SwitchEngine` calls `switchEngine`, as they called the methods of the
  ports.
- **`cmd/duq-node`** gives the method values `host.Installation{}.Switch` and
  `host.Readiness(cfg.NotifySocket).Ready`.

## Decisions

- **D-1** No behaviour changes; the tests of `internal/node` (the readiness sent once, a failed readiness, a switch
  that fails, a refused key) cover both functions and stay as they are but for what they give `NewService`.
