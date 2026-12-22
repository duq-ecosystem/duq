## Context

`connectors.Servers` is the port between the manager and the client of the MCP servers. On `master` each of its
methods returns a result and an `error`. Inside one session the SDK calls back into Duq — the fetch of a sign-in,
`Grants.Keep`, `Grants.Renew` — and returns whatever failed as one error whose type it does not keep: a status of
HTTP is a text, a closed stream hides the write that closed it. The client therefore set flags in its transport (a
401, a response past the bound, another origin) and rewrote the error after the session; the manager marked its own
store's errors and treated every unmarked error as the server's.

What the SDK gives, read in `github.com/modelcontextprotocol/go-sdk@v1.9.1`:

| Fact | Where | What follows |
|---|---|---|
| A status that is not 2xx becomes `fmt.Errorf("%s: %v", summary, http.StatusText(code))` | `mcp/streamable.go:2812-2847`, `mcp/sse.go:458-460,594-595` | The status is known only to the transport that saw the response |
| At 401 or 403 the transport calls `OAuthHandler.Authorize` when it has a handler, and wraps its error with `%w` | `mcp/streamable.go:2557-2579` | An error of the fetch stays in the chain |
| A token source that fails is the request's error, wrapped with `%w`, but an `invalid_grant`, after which the request is sent without a token | `mcp/streamable.go:2671-2694` | A refused renewal is the server's 401 that follows it |
| An error of `NewTokenSource` is wrapped with `%w` | `auth/authorization_code.go:776` | An error of `Grants.Keep` stays in the chain |

## Decisions

- **D-1 The port returns three things apart.** `Tools`, `Call` and `SignIn` return their result, a
  `connectors.Failure` and an `error`. `Failure` is `Kind` and `Cause`; its zero value is none. The error is Duq's own
  failure. A method returns at most one of the three.
- **D-2 Three kinds.** `Refused`: the server answered with the status 401, at its own origin, to a session that does
  not sign in; or it was asked for a sign-in over a transport Duq does not sign in over. `Answered`: an answer came
  and the session could not go on with it — an error of JSON-RPC, a status that is not 2xx, an answer that is not one
  of MCP, a response past the bound, a request to another origin. `Unreachable`: the last request got no answer, the
  end of the session's time included. The manager acts on `Refused` alone; it tells the two others with the same
  words, `did not connect`, `did not answer`, `did not sign in`, followed by the cause.
- **D-3 The note of a session.** One value of the client per session, `seen`, is the `http.RoundTripper` under both
  HTTP clients of the session, the server's and the authorization server's. At every exchange it notes what the
  outside did: no answer (`Unreachable`) or an answer (`Answered`), without a cause. The server's own transport,
  `headers`, which sets the connector's headers and bounds a response, notes over it, with its cause, what ends the
  session whatever follows: a request it refused to another origin, a response past the bound, and, in a session
  that does not sign in, a 401. A note with a cause is replaced only by another with a cause: the SDK goes on after
  the answer that ended a session — it falls back from `server/discover` to `initialize`, asks the authorization
  server's metadata after a 401 — and those exchanges are not what ended it. In a session that signs in a 401 is not
  noted: it begins the sign-in, and what ends the session is what follows. The note is read when the work of the
  session returned and before the session is closed.
- **D-4 What ended a session.** When a session fails: a step of Duq's own that failed in it makes it Duq's error; no
  note — no exchange with the outside — makes it Duq's error; otherwise it is the failure the note holds, whose
  cause, when the note carries none, is the session's error. No kind is a default.
- **D-5 A step of Duq's own.** The client calls three things of Duq inside a session: `fetch`, `Grants.Keep` and
  `Grants.Renew`. Their errors are wrapped in the client's type `own`, found by `errors.AsType` in the session's
  error, whose chain the SDK keeps (the table above). Two are not Duq's: a `connectors.RefusalError` of `fetch`, what
  the authorization server sent to the callback, and the error of the token endpoint inside a renewal, which `Renew`
  hands back; both stay in the cause of the failure the note holds.
- **D-6 A sign-in returns the refusal as its cause.** The cause of the failure of `SignIn` holds, for `errors.As`,
  the `RefusalError` of `fetch`; an answer of the token endpoint that names an error is turned into one; over `sse`
  the failure is `Failure{Refused, ErrNoSignIn}`, returned before the session is built.
- **D-7 The manager reads the value.** `apart`, `errStore` and the two wraps of the store's errors go. An error of
  `Servers` is returned as the core's. A `Refused` at a listing or at a call begins a sign-in. Any other failure is
  told and removes nothing. The one error of Duq's own port the manager names is the `ErrNotFound` of the store of
  secrets inside a call: its sign-in was removed while the call renewed it, which `audit-faults` tells as the call's
  failure.
- **D-8 When a kept connector is removed.** In one place, the end of a sign-in: a connector that was kept and is not
  connected, whose sign-in — begun only because its server answered `Refused` — ended before a link without an error
  of Duq's own. The removal in `finish` after a failure that is not a refusal goes, with the end of the sign-in
  under way it made.
- **D-9 The removal is one ordered rule.** `Manager.Remove` ends the wait of the connector's sign-in and returns once
  it ended; `vault.forget` deletes `connector/<name>` and `oauth/<name>` in the one place a renewal takes;
  `Store.Remove` deletes the row, and the tools with it by the foreign key. The code is as `signin-kept` left it; the
  rule and its reason are now a requirement.
- **D-10 A schema is read where the definition is.** `Manager.choose` leaves out a definition whose input schema
  `toolschema.Check` cannot read, with the others it leaves out; a definition without a schema is one of them, and
  the client of the servers gives every definition the schema the server sent. `internal/discovery` returns the error of a listed
  tool's schema, at `tool_search` (named with the tool) and at a call; `fields` returns it.
- **D-12 A sign-in removed before a renewal has no kind.** `grants.Renew` of the manager's vault, which reads the
  grant and finds none, returns the manager's error `errSignedOut`. The port has no value for it and gets none: a
  `Failure` is what a server did, and the server was not asked; it is not Duq's failure either, a removal while a
  call ran is in order. The port promises that its error holds in its chain the error `Grants` returned, so
  `Manager.call` reads its own value back, `errors.Is(err, errSignedOut)`, and answers the error result
  `<title> did not answer: its sign-in was removed`, as `audit-faults` fixes its beginning. It sorts no error it
  did not make.
- **D-13 The list says what is kept.** `Manager.List` ends the line of a connector that is not connected with
  `, waits for a key` when a header asked of the owner has no kept value, else `, waits for a sign-in` when
  `Connector.SignIn` holds a link, else `, not connected`. Nothing new is kept for it.
- **D-14 A kept tool is read by the same rule.** `Manager.kept`, which reads the kept tools for the provider's list
  and for a call, leaves out a tool whose schema `unreadable` — the function `Manager.choose` leaves a definition out
  by — does not read: a tool kept before this change is not given to the model, a call of it is one of an unknown
  tool, and a refresh tells it as gone. The discovery is given no such tool and guards nothing.
- **D-11 A notice not taken ends the run.** `cmd/duq` keeps one channel of one place, `untold`: `notify` puts there,
  without waiting, the error of the first `agent.Notify` that fails, and `run` ends on it as it ends on the end of the
  HTTP server. The manager's `Notify` stays a function without a result: a sign-in that ended has nobody to return
  to.

## Structure

- `internal/connectors`: `Kind`, `Refused`, `Answered`, `Unreachable`, `Failure`; the three methods of `Servers`;
  `ErrUnauthorized` goes. It imports what it imported.
- `internal/connectors/mcp`: `client.go` — `seen` (D-3, D-4), `headers` over it, `own` (D-5), `session` and `open`
  return `(Failure, error)`, `connection` returns no error; `oauth.go` — `SignIn` (D-6), the fetcher of a session
  that does not sign in, the wraps of `fetch`, `Keep` and `Renew`. `refuse`, `told` and the three flags go. It imports
  what it imported.
- `internal/connectors/manager`: `vault.go` (D-7), `manager.go` (`finish`, `definitions`, `Refresh`, `choose`: D-7,
  D-8, D-10), `provider.go` (`call`: D-7), `signin.go` (`exchange`, `signInEnd`: D-6, D-7). It imports what it
  imported.
- `internal/connectors/connectorstest`: the servers in memory return the three (`Server.Failure`,
  `Server.SignInFailure`, `Server.SignInEnd` are failures; `Server.Err` goes); `ServersContract` carries the port's
  contract: a server that answers 401 is `Refused`, one that answers with an error of its own is `Answered`, one that
  cannot be reached is `Unreachable`, a `RefusalError` of the fetch is the cause of the sign-in's failure, and an
  error of `Keep` or of another fetch is the error and no failure.
- `internal/discovery`: `call`, `search`, `fields` (D-10).
- `cmd/duq`: `core.go` (D-11).

## Size

Working lines, without blank and comment lines and without tests, before and after:

| Package | Before | After | Why |
|---|---|---|---|
| `internal/connectors` (the ports) | 148 | 157 | `Kind`, its three values and `Failure`; `ErrUnauthorized` goes |
| `internal/connectors/manager` | 1286 | 1274 | the marks, `apart` and the removal after any failure go; `errSignedOut`, the third ending of the list and the rule of a kept tool come |
| `internal/connectors/mcp` | 331 | 344 | what ended a session is decided here: `seen`, `own` |
| `internal/connectors/connectorstest` | 731 | 746 | the contract of the port: three kinds, the refusal and the errors of a sign-in |
| `internal/discovery` | 213 | 217 | two errors that were replaced by a value are returned |

The code that decides is not smaller: before, nothing decided — one line, `return err, nil`, made every unmarked
error the server's. The decision is now made once, in the client, and the manager lost every place that guessed.

No package, dependency, variable, table or process is added. Libraries: none new. `errors.AsType` is the standard
library's (https://pkg.go.dev/errors#AsType); `OAuthHandler`, `AuthorizationCodeHandler` and the transports are the
SDK's, read in its source at the lines above.

## Alternatives

- **A typed error of the port, found by `errors.As`.** Refused: the two kinds would still travel as one `error`, and
  an error nobody typed needs a default again.
- **Unmarked is the server's, with a kind that removes nothing.** Refused by the brief: an error nobody classified is
  Duq's failure.
- **Unmarked is Duq's, the server's failures found by the types of the SDK's errors.** Refused: the SDK gives a status
  as a text, so an address that answers a page of HTML would be an error of the core, and a command of the core that
  returns an error ends the core with its message unconfirmed.
- **The transport returns an error in place of a 401.** Refused: a session that signs in needs the response, and the
  SSE transport reports the write's error or the end of its stream, whichever comes first.
- **One transaction over the secrets and the row.** Refused: see the proposal.
- **Keep a tool with an unreadable schema and refuse its call.** Refused by the brief: it is refused where it is
  read.
- **`Notify` returns its error to the manager.** Refused: `Manager.Start` could return it, the end of a sign-in could
  not; one way for both.

## Risks

- [A step of Duq's own that fails right after an answer of the outside, which the client does not call itself — a
  defect of the SDK or of the client's work on an answer — is told as the server's `Answered`] → it is never
  `Refused`: nothing is removed and no sign-in begins; the cause is told whole.
- [A session that failed for another reason after a response past the bound or a refused address is told as that] →
  as before this change; none is `Refused`.
- [`connectors.ErrReturn` is still in the hub's errors, and nothing reads it as a mark] → it is the words of the
  hub's failure in a notice; `sign-in-return` fixes it in four scenarios, and it stays.
- [A tool kept before this change with a schema Duq cannot read fails every search] → the error names the tool; a
  refresh of its connector leaves it out.
- [A tool kept with an unreadable schema is still named by `/connectors` until a refresh] → it is what the store
  holds; the model is not given it.
- [A connector whose link went bad is listed `not connected`, where it was `waits for a sign-in`] → the link is not
  kept, and the list says what is kept (D-13); connecting it again gives a new link.
- [The core ends on a notice the journal does not take] → the journal is the core's one source of truth, and every
  other append it refuses ends the core; the next start ends the sign-ins left begun.

## Migration Plan

No migration and no step of the owner. A rollback to the version before reads the same tables and secrets.
