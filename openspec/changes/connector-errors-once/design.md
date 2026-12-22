## Decisions

- **D-1 `headers.told` is the one place.** The transport of a session, `headers`, is the only witness of what the
  server answered: the SDK returns errors of its own that do not hold the transport's. `told(err)` returns, for a
  failed session, the refusal of another address when one was noted, `ErrTooLarge` with the bound when a read went
  past it, and otherwise `err`. `session` and `SignIn` both pass the error of `open` through it.

- **D-2 A 401 is unauthorized only where nothing signs in.** `session` returns `ErrUnauthorized` for an error after
  a response with the status 401, after `told`; `SignIn` does not, since its server's first answer is a 401.

## Risks

None known.
