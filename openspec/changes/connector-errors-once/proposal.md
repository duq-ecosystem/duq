## Why

The client of the MCP servers names what a server answered in `Client.session` alone: the refusal of another
address, `ErrTooLarge` with the bound, `ErrUnauthorized`. `Client.SignIn` opens its session by the same `open` and
applies none of them, though the port states the bound for each method: a server that answers a sign-in with more
than Duq reads ends it with the SDK's `connection closed: calling "initialize": … http: request body too large`, and
one that sends the sign-in to another address with the SDK's text of a failed request.

`ErrUnauthorized` is rightly absent from a sign-in: the server's 401 is the question a sign-in answers. The port's
text says "each" of it too, which no implementation does.

## What Changes

- One function names what the answers of a session's server make of its error, for `Tools`, `Call` and `SignIn`:
  the refusal of another address, and `ErrTooLarge` with the bound.
- `ErrUnauthorized` stays the answer of `Tools` and `Call`, and the port says so.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: the port `connectors.Servers` states which methods return which error.

## Requirements of open changes this change builds on

`The port connectors.Servers` is taken from `connector-faults`, unarchived on `master`.

## Impact

Code: `internal/connectors/mcp/client.go` (`headers.told`; `session`), `internal/connectors/mcp/oauth.go` (`SignIn`).

Stored: nothing. Dependencies: none.

Deliberately absent: the handler of a sign-in still answers the SDK's second question for a code with the error of
the first fetch. Ending the session by a cancel with that cause was written and measured: the same number of lines,
the same guard in another form, and a time limit at `Connect` loses the SDK's text. The origin is the SDK's fallback
from `server/discover` to `initialize`, outside this repository.
