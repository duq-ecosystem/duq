## Structure

- `checkToken` compares the error of `telego.NewBot` with `telego.ErrInvalidToken` and `telego.ErrEmptyToken`, the
  two errors of a token; the third, of the bot's options, is returned.
- `readCoreEngine` returns `func(secrets.Store) (engine.Engine, error)`: for an adapter with a runtime the function
  dials `DUQ_ENGINE_ADDR` and returns the client, otherwise it builds the adapter with its credentials.
- `catalogue` has the field `kept connectors.Store`; `free` reads the kept connector of a name from it.

## Decisions

- **D-1** No behaviour a user observes changes; the tests that exist cover every changed part and stay as they are.
  The returned error of the bot's options cannot be reached through `checkToken` today, since `DUQ_TELEGRAM_API_URL`
  is required and not empty, so no test can show it.
