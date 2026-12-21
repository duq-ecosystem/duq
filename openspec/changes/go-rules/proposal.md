## Why

A review against the Go project's own review comments, the Uber and the Google style guides, each finding checked
again against the code, found places where the code departs from them without a decision of the project: goroutines
nobody waits for, panics outside `main`, a background context in an adapter, results that say "refused" by an empty
value, durations kept as bare integers, constructors that hide their type, and names the guides ask otherwise.

## What Changes

- Every goroutine has a waiter: the sign-ins of the connectors are waited for when the core stops; the reader of a
  runtime's standard error is waited for by `Close` and `Stop`; `Stop` waits for the exit also when the kill failed.
- No panic outside `main`: the request identifier is `crypto/rand.Text()`; an invariant that fails returns an error;
  the page of a callback returns instead of aborting the handler.
- The Claude adapter starts its CLI under `context.WithoutCancel` of the step's context, as the Antigravity adapter
  does; its two `nolint` directives are gone.
- The health handler logs the error of a failed ping.
- A wrapped error stands at the end of its message; the error of a response that is too large is a whole sentence.
- A context is the first parameter.
- A refusal is a second result, not an empty value: the check of a channel's credential, the token read from the
  CLI's screen, the reasons the connectors' helpers return.
- A number of seconds says so in its name.
- A constructor returns its type: the four that return an interface over an unexported type return the exported
  type.
- A slice kept or given across a package's boundary is a copy.
- Names: the error type `failure` is `failureError`; a receiver is the abbreviation of its type; no local name
  shadows an imported package; composite literals of several fields name them; a type is declared before its
  methods.
- Nothing the owner observes changes. The names of the environment variables do not change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the code keeps the Go review rules the project has not decided against.

## Impact

Code: `internal/connectors/manager`, `internal/connectors/mcp`, `internal/connectors` (one error's text),
`internal/engine/process`, `internal/engine/claude`, `internal/engine/remote`, `internal/api`, `internal/approval`,
`internal/channel`, `internal/channel/telegram`, `internal/command/enginecommand`, `internal/discovery`,
`internal/credentials/store`, `internal/install/screen`, `internal/agent`, `cmd/duq`. Stored: nothing. Dependencies:
none. Absent on purpose: the tests' style, a change of its own; the uncancellable read of a terminal in
`screen/plain.go`, which the operating system gives no way to end; the decided departures listed in the review
(ports beside their values, the package name `api`, sentences as engine errors).
