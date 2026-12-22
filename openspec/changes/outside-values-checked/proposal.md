## Why

Two values that come from outside the program are used without a check of their form, and each ends the core.

- **A tool call index of the provider's stream is used as a length.** `mergeToolCalls` of the `native` adapter grows
  the slice of a message's tool calls to the index a chunk names and refuses a negative one only. One chunk with the
  index 20 000 000 allocates that many calls; the adapter runs in the core's own process, so a broken or hostile
  provider ends Duq whole.
- **A kept sign-in is read in two places, and neither checks that it holds a token.** A row `oauth/<name>` whose JSON
  has no token, `{}`, is dereferenced nil when a session of that connector is built: the core panics at every call of
  the connector, and again after each start. The second reader, the renewal, takes the same grant as a failure of the
  token endpoint: one damage, a panic in one place and an error of `oauth2` in the other.

`AGENTS.md`: raise on an unexpected condition; fix the place where the defect originates.

## What Changes

- A piece of a tool call names a call the message already holds or the next free one. Any other index, a negative
  one included, fails the step with `the model provider sent tool call index <index> after <calls> calls`. The loop
  that grew the slice is one append; the text `the model provider sent negative tool call index <index>` goes.
- A kept sign-in is read by one function of `internal/connectors/mcp`, used where a session is built and where a
  renewal reads the grant kept last. It refuses a grant without a token with `the kept sign-in has no token`, an
  error of Duq's own: no failure of the server, no request to the token endpoint.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-native`: what the adapter takes as a tool call index of the provider's stream.
- `connector-sign-in`: what a kept sign-in is read as.

## Requirements of open changes this change builds on

None: both requirements are added, and no open change adds one of their names.

## Impact

Code: `internal/engine/native/stream.go` (`mergeToolCalls`), `internal/connectors/mcp/oauth.go` (`keptGrant`, its two
callers).

Stored: nothing. The form of the secret `oauth/<name>` does not change.

Dependencies: none added, none removed.

Deliberately absent:

- No bound on the number of tool calls of one message, and none on the size of a stream.
- No repair, removal or new sign-in of a connector whose kept sign-in has no token: the damage is told as Duq's
  error at every call, and the owner removes the connector.
- No check of any other field of a kept sign-in: an empty token endpoint or client is refused by the renewal, as
  before.
- No recovery from a panic anywhere.
