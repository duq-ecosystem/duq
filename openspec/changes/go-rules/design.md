## Decisions

- **D-1 Goroutines.** `SignIns` gains a `sync.WaitGroup` its sign-ins are started under (`wg.Go`) and `Close()`,
  which ends every sign-in under way and waits; `cmd/duq` calls it when the core stops, before the store closes.
  `process.Start` keeps a channel closed when the reader of standard error ends; `Close` and `Stop` wait for it
  after the exit. `Stop` waits for `exited` whatever `Kill` returned and joins the errors.
- **D-2 Panics.** `api.go`: the identifier is `rand.Text()`, taken by `WithRequestID` and given to the log line; no
  `panic`. `approval.go:42` and `manager/provider.go` (the schema of a managing tool): the constructors return an
  error, which `cmd/duq` returns. `api/public.go`: `page` returns. forbidigo refuses `panic(` outside `cmd/` and
  `_test.go`.
- **D-3 Context.** `claude/process.go` takes the step's context and starts the CLI under
  `context.WithoutCancel(ctx)`; `mcp/oauth.go` `source(ctx, refresh, ...)`.
- **D-4 Errors.** `api.Health` logs the ping's error at the level error. `connectors.ErrTooLarge` is
  `the response is too large`, wrapped as `"more than %d bytes: %w"`; `screen/plain.go:154` likewise ends with `%w`.
  The text the owner reads of a too-large response is stated in the report of the task if it changes.
- **D-5 Refusals.** `Credential.Check` returns `(reason string, refused bool, err error)`; the Telegram adapter's
  check and the installer follow, and the `nolint:nilerr` of `telegram.go` goes if the linter no longer needs it.
  `claude/signin.go`: the function that reads the token returns `(token string, ok bool)`. In
  `internal/connectors/manager` and `internal/discovery` a helper that returns `""` for "fine" returns
  `(reason string, ok bool)`; `tools.Tool.Card`'s contract (`frozen == nil` refuses) is unchanged, being the port's
  documented form.
- **D-6 Seconds.** The fields `EngineTimeout`, `Timeout`, `SignInTimeout` of `cmd/duq` and `PollTimeout`,
  `PollGrace` of the Telegram adapter gain the suffix `Seconds`; their `env` tags do not change.
- **D-7 Constructors.** `enginecommand.New`, `discovery.New`, `credentials/store.New`, `screen.NewPlain` return
  pointers to exported types named for what they are; their callers and the interface assertions follow.
- **D-8 Copies.** `enginecommand.New` and the Telegram draft keep `slices.Clone` of the slice they are given.
- **D-9 Names.** As the proposal lists; the places are those of `reviews-2026-12-21/verify-go-rules.md` 17b–17g of
  the process repository, each fixed where the present code still has it.

No behaviour changes but D-1's waits and D-4's log line. Where a decision cannot be made without changing what the
owner reads or a stored value, the executor stops and reports.
