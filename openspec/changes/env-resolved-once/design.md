## Context

The installer writes `.env` as the lines of `.env.example`, each variable with its value. A value comes, by the order
of preference, from the environment (first for `DUQ_IMAGE` and `DUQ_ENGINE`), the existing `.env` (of the same engine
for the variables of the engine), the environment, what the run asks or generates, and `.env.example`; four variables
are derived for the engine and never kept.

## Structure

No package, port, table, variable or library is added. All of it is `internal/install/config.go`.

| Name | What changes | Decision |
|---|---|---|
| `configuration` | Two maps: `example`, the variables of `.env.example`, and `values`, those the installation has a value of | D-1 |
| `resolve` | New, in place of `newConfiguration` and `current`: decides `values` once | D-1 |
| `configuration.value` | The value the installation has, else that of `.env.example` | D-1 |
| `configuration.variables` | New: every variable of `.env` with its value on the engine, the derived ones included | D-2 |
| `envText` | New: the text of `.env` from the variables | D-2 |
| `configuration.current`, `configuration.text`, `newConfiguration` | Deleted | D-1, D-2 |

## Decisions

- **D-1 What the installation has is decided once.** `resolve` reads the existing `.env` and the environment by the
  order of preference and keeps, for each variable of `.env.example`, the value the installation has. The existing
  `.env` of another engine gives no `DUQ_ENGINE_URL` and no `DUQ_ENGINE_RUNTIME`: the engine is known when it is in
  the environment or in the existing `.env`, and an engine the run still has to ask is another one. A variable the
  run finds out — the channel, the engine, a generated key, the path of an installed runtime — is written into
  `values`; a variable that is not in it is one the installation lacks.

- **D-2 The variables come before the text.** `variables` returns the map `.env` is written from: `.env.example`,
  over it `values`, over it what follows from the engine. `envText` writes the lines. `configure` returns the map to
  the steps that read a variable (the image, the node's name and key, the check of the channel's credential).

  *Rejected:* keep the text as the source and parse it where a value is needed. It is what the code did: one fact in
  a map and in a text made from it.
