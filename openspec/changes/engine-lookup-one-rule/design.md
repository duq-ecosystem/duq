## Context

`internal/engine/adapter` holds what an engine adapter declares, `Adapter`; `internal/engine/registry` holds the one
map of the adapters and is the only importer of an adapter; `internal/install` is given that map as `Options.Engines`
and imports `internal/engine/adapter`, never the registry's map by name in its tests, which give it adapters of their
own.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `adapter.Named` | New: the adapter of a name among the adapters given; an unknown name is refused with the names | D-1 |
| `registry.Get` | Returns `adapter.Named(Adapters(), name)`; its own text goes | D-1 |
| `install.engineAdapter` | Deleted; its three callers call `adapter.Named` | D-1 |

`internal/engine/adapter` imports `maps`, `slices` and `strings` of the standard library; `internal/install/engine.go`
no longer needs them for an engine.

## Decisions

- **D-1 The lookup lives where both readers can import it.** `Named(adapters, name)` returns the adapter, or
  `unknown engine "<name>": one of <the names, sorted, joined by a comma and a space>`. The registry gives it its
  map, the installer the map it was given, so the tests of the installer keep their own engines.

  *Rejected:* the installer calls `registry.Get`: `internal/install` would import every engine adapter through the
  registry, and its tests could no longer give it engines of their own. *Rejected:* the two lookups kept, with one
  text copied into both: the rule would still be written twice.

- **D-2 One text (the open question of the proposal).** The installer's text is kept, the registry's goes. The
  three scenarios that pin `no engine adapter named "nothing"` take the one text.
