## Context

The MCP specification, revision 2025-11-25, Transports, Session Management
(`https://modelcontextprotocol.io/specification/2025-11-25/basic/transports#session-management`):

1. A server MAY assign a session ID at initialization, in the header `MCP-Session-Id` of the response that carries
   the `InitializeResult`.
2. The client MUST then include it in every subsequent request.
3. The server MAY terminate the session at any time, after which it MUST answer requests with that ID with 404.
4. A client that receives 404 for a request with the ID MUST start a new session by a new `InitializeRequest`
   without an ID.
5. A client that no longer needs a session SHOULD send `DELETE` with the ID.

The revision 2026-07-28 has no session of the protocol: every request carries its own metadata, and what the SDK
calls a session there holds the stream of `subscriptions/listen`.

The SDK `github.com/modelcontextprotocol/go-sdk` v1.9.1, read in its source (`mcp/client.go`, `mcp/streamable.go`,
`internal/jsonrpc2/conn.go`):

- `Client.Connect` returns a `ClientSession` meant to be kept: it carries the session ID on every request
  (`setMCPHeaders`), and `Close` sends the `DELETE` of item 5.
- A 404 for a request with the ID is `ErrSessionMissing`: the connection fails (`failConnection`), every later
  request fails, `Close` sends no `DELETE`, and `ClientSession.Wait` returns. The tests of this change show it for a
  404 without a body and for one with a JSON-RPC error of the identifier `null`.
- In a session of an earlier revision the SDK fails the connection the same way at any answer it cannot go on
  after, such as a status outside 2xx that is not 429, 502, 503 or 504 and carries no JSON-RPC error. A request the
  transport could not send, and a request ended by its context, leave the session as it was.
- A request is sent in the context of its call (`Write`), and so is every exchange of `OAuthHandler.Authorize`. The
  token of a request is asked of the token source without a context (`TokenSource.Token`).

## Structure

| Package | Change |
|---|---|
| `internal/connectors` | `Servers` is `Open` and `SignIn`. `Session` is `Tools`, `Call`, `Changed`, `Ended` and `Close`. `Listing` is deleted |
| `internal/connectors/mcp` | `Client.Open` connects the SDK's session and returns it as a `Session`; `Tools` and `Call` are its methods. `session` and `listens` of the client, and `revisionListens`, are deleted. The note of what the outside did (`seen`) becomes the note of a request, `said`, carried in the request's context; `outside` and `headers` note into it. `asked` marks the error of a token endpoint that failed a renewal |
| `internal/connectors/manager` | `lists` holds the session of a connector with the list read in it. `Manager.session` is the one place a kept connector's session is taken or opened; `Manager.listing` reads the list in it; `call` calls in it |
| `internal/connectors/connectorstest` | The servers in memory open sessions; `Servers.End` has a server end its sessions, `Sessions` and `Opened` count them; `ServersContract` follows the port |

`cmd/duq` does not change: it gives the manager the client as `connectors.Servers` and closes the manager when the
core ends. No library is added. The import rules of `.golangci.yaml` do not change.

## Decisions

- **D-1 One session, one holder.** `Manager.session(ctx, connector)` returns the session held for the identity of a
  connected connector, or opens one by `Servers.Open` and holds it. `listing` and `call` take the session there and
  nowhere else. The map is under a mutex that is not held while a server is asked. Of two that open at once, the
  first to hold its session keeps it; the other closes its own and uses the held one, so that no session in use is
  closed under its user.
- **D-2 The list in the session.** A reader takes `Session.Changed`, then reads `Session.Tools`, and holds the
  choice with that channel. The SDK's `ToolListChangedHandler` closes the channel and arms another, so a word of
  the server that arrives while a list is read marks that list. A list whose channel is closed is read again in the
  same session.
- **D-3 The end.** `Session.Ended` is closed when the SDK ends the connection (`ClientSession.Wait` returns, on a
  goroutine that lasts as long as the session) and when a request in the session ended as a refusal (401): the
  sign-in of a session is the one it was opened with, and the manager begins a new one. `Manager.session` finds a
  held session ended, closes it, and opens another. This is the only reopening: there is no retry, no timer and no
  count. Between the failed request and the return of `Wait` a request may still meet the dead session and fail as
  the first did.
- **D-4 The request that met the end** is returned as the server's failure, with the SDK's error as its cause, and
  is not sent again.
- **D-5 The note of a request.** `noting` puts a `said` into the context of the opening of a session and of each
  request; `outside.RoundTrip` and `headers.RoundTrip` note into the one of the request they carry, and an exchange
  of no request (the `DELETE` of a close, the stream of `subscriptions/listen`) into one nobody reads. `said.ended`
  decides as `seen.ended` did. A renewal of the token has no context of its request, so the token endpoint's error
  is marked `asked`, which `ended` takes for an exchange with the outside.
- **D-6 The sign-in of a kept session.** Its token source keeps and renews the grant in a context that lasts as
  long as the session (`context.WithoutCancel` of the opening's), not in the context of the request that opened it.
  Each request of such a session to the authorization server is bounded by `DUQ_CONNECTORS_TIMEOUT`, the `Timeout`
  of its HTTP client, as it was bounded by the time of its call before. A session that signs in (`SignIn`) is
  bounded by its context alone, as before.
- **D-7 The close.** `Manager.Close`, the removal of a connector, and the finding of an ended session close a
  session; the SDK sends the `DELETE` of item 5 unless the server ended the session.

## Risks

- A server that ends idle sessions fails the first call after the idle time, once; the model sees
  `<title> did not answer: …` and the next call opens a session. Sending the call again was not taken (proposal,
  deliberately absent); it is the owner's to decide.
- A server of the SSE transport holds its event stream for as long as its session is held.
