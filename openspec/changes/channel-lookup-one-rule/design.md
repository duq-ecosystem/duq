## Context

`internal/channel/adapter` holds what a channel adapter declares, `Adapter`; `internal/channel/registry` holds the one
map of the adapters and is the only importer of an adapter; `internal/install` is given that map as
`Options.Channels` and imports `internal/channel/adapter`, and its tests give it channels of their own.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `adapter.Named` | New: the adapter of a name among the adapters given; an unknown name is refused with the names | D-1 |
| `registry.Get` | Returns `adapter.Named(Adapters(transport), name)`; its own text goes | D-1 |
| `install.channelInstall` | Asks `adapter.Named`; keeps the refusal of a channel without the pairing | D-1 |

`internal/channel/adapter` imports `fmt`, `maps`, `slices` and `strings` of the standard library, which its import
rule allows; `internal/channel/registry` no longer imports `fmt`.

## Decisions

- **D-1 The lookup lives where both readers can import it.** `Named(adapters, name)` returns the adapter, or
  `unknown channel "<name>": one of <the names, sorted, joined by a comma and a space>`. The registry gives it its
  map, the installer the map it was given, so the tests of the installer keep their own channels.

  *Rejected:* the installer calls `registry.Get`: `internal/install` would import every channel adapter through the
  registry. *Rejected:* one generic lookup for engines and channels: see the proposal, under what is deliberately
  absent.
