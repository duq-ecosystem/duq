## Decisions

- **D-1** `install.Switch` writes `.env` only when its engine is another one, and calls `start` always. `docker compose
  up -d --wait` changes nothing of a stack that runs as its files say, so a switch to the engine that runs costs the
  read of its state. The path of the runtime is checked only for another engine: the one `.env` names is mounted by
  Docker Compose, which refuses a path that is not there.
- **D-2** `connectors.ErrNotFound` of the store, after the connector was read, means it was removed meanwhile. Two
  places say so: `unlessRemoved` turns it into the answer `notConnected` for the actions with one connector
  (`SetTools`, `Refresh`, `connected`, the card of `connectors_set_tools`), and `Manager.tools` reads the tools of one
  connector of a list, none for a removed one (`List`, `kept`).
- **D-3** `Manager.drop` takes `ErrNotFound` of the last deletion as its end: the connector is gone, which is what it
  was asked for.
- **D-4** `readSecret` marks with `errStore` a failure of the store alone. `secrets.ErrNotFound` is an answer of the
  store: at a renewal it means that the sign-in was removed, and `apart` gives it to the call as its failure.
- **D-5** `vault.renewing` takes the one place of renewal or returns the error of the context that ended first; `Renew`
  and `forget` both take it so.
- **D-6** `remote.Server` holds one place for a step, a channel of one, taken for the time of `Engine.Step` or given up
  with the error of the stream's context. The lock is the server's and not the adapters': the contract of the port,
  one step at a time, is broken by the wire alone, which returns to the caller before the served step has ended.

## Structure

No port, package, dependency, variable or stored value is added.

## Alternatives

- **Write `.env` after the stack started.** Refused: Docker Compose reads the engine from `.env`.
- **Hold a connector locked through an action.** Refused: a removal would wait for a server that hangs.
- **Have the client wait for the served step's end before it returns.** Refused: a cancelled stream carries nothing
  more, and a core that restarts has no client to wait.

## Risks

- [A switch to the engine that runs now asks Docker] → it needs Docker, as every other switch does, and takes seconds.
