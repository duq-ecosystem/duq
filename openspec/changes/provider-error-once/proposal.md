## Why

When the model provider answers with an error whose body is not its JSON, a page of a gateway for one, the `native`
adapter tells the failure twice: `the model provider answered 502: Bad Gateway`, and, joined to it, the error of
decoding the body, `invalid character '<' looking for beginning of value`. The second telling says nothing the
first does not, and it is what the owner reads after `Turn failed:`.

## What Changes

- A response of the provider with an error status is told once: with the provider's message, or with the text of
  the status when the body holds none.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-native`: what an error of the provider without a message is told as.

## Impact

Code: `internal/engine/native/wire.go` (`do`). Stored: nothing. Dependencies: none.

Deliberately absent: the body of an error is not shown and not logged; no retry of the call.
