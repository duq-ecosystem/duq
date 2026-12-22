## Context

`credentials(adapter, name, dir, store)` returns the keeper of an engine's sign-in. `serveEngine` calls it for an
adapter with a runtime, with no store; `readCoreEngine` calls it with the store the core has opened;
`configuredEngine`, for `duq login`, has to open the store itself, and only when the sign-in is kept there, since
the runtime's container has neither the database nor the key of the store.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `keptInStore` | New, in `login.go`: whether the sign-in of an adapter is kept in the store of secrets | D-1 |
| `credentials` | Its case of the store is `keptInStore`; it returns what it returned | D-1 |
| `configuredEngine` | Opens the database when `keptInStore`, and calls `credentials` once | D-1 |

## Decisions

- **D-1 The case of the store has one name.** `keptInStore(adapter)` is `adapter.Credentials && !adapter.Runtime`.
  `credentials` asks it first, then gives the file to any other adapter that keeps a sign-in, and nothing to the
  rest: the same three places as before. `configuredEngine` begins with a database that holds no store and whose
  closing does nothing, replaces it by the opened one when `keptInStore`, and gives its store to `credentials`.

  *Rejected:* `credentials` takes the function that opens the store and calls it in its third case. It removes the
  condition as well, but `credentials` then returns an error, a result of no keeper and no error among them, and
  `serveEngine` and `readCoreEngine` each handle an error their call cannot return: about twelve lines more for the
  same rule. *Rejected:* a look at the type of what `credentials` returned, to learn that it needs a store: the rule
  would be read off its result.
