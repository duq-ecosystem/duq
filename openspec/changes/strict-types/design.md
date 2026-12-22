## Structure

- `internal/environment`: `Name[T, F any](field func(cfg *T) *F) string`. Nothing else of the package changes; its
  callers write the type of the field in the function they give.
- `internal/connectors/registry`: `get[T any](ctx, c, path) (T, error)` replaces the method `get(ctx, path, v any)`;
  the answer of a search is the type `page`.
- `internal/agent`: `event[T any]` is the type of an event of a turn whose data is a `T`; its method `of(data T)`
  gives the `record` to append, and `on(e event[T], handle func(*state, *turn, T) error)` gives the handler of the
  fold for the events of that type. `record` keeps no `any`.

No package gains or loses an import, and no library is added.

## Decisions

- **D-1** The second type parameter of `Name` is inferred from the function literal, so a call names only the field
  and its type: `environment.Name(func(c *config) *string { return &c.Name })`.
- **D-2** `get` is a function, not a method: a method of Go has no type parameters of its own.
- **D-3** The events `input.received` and `owner.greeted` stay plain names: they are not appended through `record`
  and not folded by a handler of a turn.
- **D-4** The part of `internal/agent` is made after the change `core-survives` is merged, which rewrites the same
  file; until then tasks 2.x stay open.
