## Context

An engine adapter either has a runtime, started from `DUQ_ENGINE_COMMAND` in `DUQ_ENGINE_DIR`, or calls a model
provider at `DUQ_ENGINE_URL`; both take `DUQ_ENGINE_TIMEOUT`. The core runs an adapter without a runtime in its
process and reaches one with a runtime at `DUQ_ENGINE_ADDR`; `duq engine` runs only an adapter with a runtime;
`duq login` runs either.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `namedEngine`, `readEngine` | New, in `core.go`: the name of `DUQ_ENGINE` with its adapter, read in one place | D-1 |
| `engineConfig` | Takes the `namedEngine` and reads the seconds of a step itself, with the place | D-2 |
| `StepLimit` | `RuntimeConfig` renamed, embedded in `ProviderPlace` and `RuntimePlace` | D-2 |
| `engineAdapter`, `NamedRuntimeConfig`, `serveConfig`, `config.EngineName` | Deleted | D-1 |
| `readCoreEngine` | Reads the engine itself and returns its name with what builds it | D-1 |
| `addresses` | Deleted; `run` and `listen` take the two addresses | D-3 |

## Decisions

- **D-1 The name is read once.** `readEngine` parses `EngineName` and looks the adapter up in the registry. The
  core's `config` no longer holds the name: `readCoreEngine` returns it, and `setup` keeps it for the command
  `/engine`.

  *Rejected:* one function that also returns the configuration. The core must not read the configuration of an
  adapter with a runtime, and `duq engine` must refuse an adapter without one first; a function that did all three
  would need a parameter telling it which adapters its caller runs, a mode in place of two plain calls.

- **D-2 The configuration is read in one place.** `engineConfig` parses `ProviderPlace` or `RuntimePlace`, each with
  `StepLimit` embedded, so `DUQ_ENGINE_TIMEOUT` keeps one tag. Every variable is refused in the text it was refused
  in. Variables that are wrong together are named together by the struct they are read in: `DUQ_ENGINE` alone, then
  the seconds of a step with the place.

- **D-3 Two addresses are two arguments.** `run` and `listen` take the address of HTTP and the one of the nodes.
