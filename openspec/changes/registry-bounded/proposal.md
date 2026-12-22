## Why

The client of the registry decodes an answer of any length: `internal/connectors/registry` reads the body of the
registry's response with no bound, while every other body the connectors read from outside — a server's response,
the hub's outcome — is bounded by `DUQ_CONNECTORS_BODY_LIMIT`. Whatever answers at `DUQ_CONNECTORS_REGISTRY_URL`
with an endless body takes the core's memory until the request's timeout.

## What Changes

- The client of the registry reads at most `DUQ_CONNECTORS_BODY_LIMIT` bytes of an answer and fails a request whose
  answer is longer, with `ErrTooLarge`.
- `deploy/.env.example` says the bound is of the registry's response too.

## Capabilities

### Modified Capabilities

- `connector-hardening`: the registry's answer is bounded.

## Impact

Code: `internal/connectors/registry/registry.go` (`New` takes the bound), `cmd/duq/core.go` (passes
`DUQ_CONNECTORS_BODY_LIMIT`), `deploy/.env.example` (the variable's comment). Stored: nothing. Dependencies: none;
`http.MaxBytesReader` of the standard library, as the client of the servers uses.

Deliberately absent: a variable of its own for the registry; the one bound of a response is the bound.
