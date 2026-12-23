## Why

A server that keeps something between two calls does not work with Duq. The client of the servers opened a new MCP
session for every request: `Call` of `internal/connectors/mcp/client.go` ran `session`, which connected, called the
tool and closed, and `Tools` did the same for the list, leaving its session open only to hear
`notifications/tools/list_changed`. A server of the Streamable HTTP transport that gives a session an identifier
(`MCP-Session-Id`, the MCP specification of 2025-11-25, Transports, Session Management) keeps what a client told it
for that session: Duq's second call arrived in another session, and the session of the first was ended by Duq's own
`DELETE`.

The origin is the port: `connectors.Servers` asked a server for one thing at a time (`Tools`, `Call`) and so had no
place for a session to live in. The session that heard the list and the sessions of the calls were two things of two
lifetimes.

## What Changes

- A connected server has one session, opened at the first need of it and kept: the list of its tools is read in it,
  every call of its tools is made in it, and the server is heard in it. `connectors.Servers` opens a session
  (`Open`), and a `connectors.Session` lists, calls, tells when the server says its list changed (`Changed`) and when
  the session ended (`Ended`). `connectors.Listing` goes.
- The manager holds the session of a connector where it held its listing (`lists`), with the list read in it. A list
  the server says changed is read again in the same session.
- A session is opened anew only when it ended. The specification names how a client learns that the server ended
  one: the status 404 for a request that carries its identifier, after which the client starts a new session. The
  SDK ends its session then, and at any answer it goes on with no session after; Duq closes the session the server
  answered 401 in, whose sign-in is the one it was opened with. The request that met the end is the server's
  failure, told as every failure is; the next need of the server opens a session.
- What the outside did in a request is noted for that request (in its context), not for the session, since a
  session now carries many requests, some at once.
- The sign-in of a kept session renews its grant after the request that opened the session ended: it lives as long
  as the session, and each of its requests to the authorization server is bounded by `DUQ_CONNECTORS_TIMEOUT`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: a connected server is spoken to in one kept session; the list is read and heard in it.

## Requirements of open changes this change builds on

| Capability | Requirement | Latest text in |
|---|---|---|
| `external-connectors` | `The list of a server's tools is held in memory` | `tools-live-in-memory` (ADDED) |
| `external-connectors` | `A listing hears the server` | `tools-live-in-memory` (ADDED) |

## What is stored

Nothing. The session of a server lives in the memory of the core, as the list of its tools does: it is the server's,
not a fact of Duq's. A core that starts holds none and opens each at its first use; a server that kept something for
the session of the core before it keeps it for a session nobody holds, and ends it by its own rule. No table, no
column, no secret, no variable.

## What is deliberately absent

- A second sending of the request that met the end of its session. The specification says to start a new session;
  it does not say to send the request again, and a server that kept something for the ended session would answer
  the repeated call without it. The model is told the failure and calls again if it chooses.
- A timer, a keep-alive or a ping that keeps a session from ending, and a count or a memory of ended sessions.
- A session kept past a restart, or its identifier stored: a start opens it anew.
- A session for a connector that is not connected: the reading of a server being connected, and a sign-in, each
  open a session of their own and close it, as before.
- A lock that makes two first users of a server open one session: both open, the first to hold its session keeps
  it, and the other closes its own and uses that one.
- A change of the sign-in (`Servers.SignIn`, `manager/signin.go`).

## Impact

Code: `internal/connectors` (`ports.go`), `internal/connectors/mcp` (`client.go`, `oauth.go`),
`internal/connectors/manager` (`lists.go`, `manager.go`, `provider.go`), `internal/connectors/connectorstest`
(`servers.go`, `contract.go`). Tests: the tests of `internal/connectors/mcp` and `internal/connectors/manager`.
Documents: `AGENTS.md` (the rows of `internal/connectors` and `internal/connectors/manager`). Configuration: none.
Dependencies: none. Migrations: none.
