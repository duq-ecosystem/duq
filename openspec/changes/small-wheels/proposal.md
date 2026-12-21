## Why

Six places write by hand what the standard library or a library already in use gives: a goroutine that stops a
server when a context ends; a version 4 UUID built from random bytes; a check of a positive number by reflection
over a struct tag; a wrapper of `http.ResponseWriter` that hides the writer's other interfaces; an OSC 8 link
written as escape codes; and a file replaced without being flushed to the disk.

## What Changes

- `context.AfterFunc` stops the engine's server.
- `uuid.NewV4` names a session of the Claude CLI.
- A configuration field that must be above zero is of a type that refuses another value when it is read.
- The request recorder of `internal/api` has `Unwrap`.
- The installer's link is `lipgloss`'s `Hyperlink`.
- `atomicfile.Write` syncs the file before it renames it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: what the standard library gives is not written again.

## Impact

Code: `cmd/duq/engine.go`, `internal/engine/claude/process.go`, `internal/environment` and the configuration
structs, `internal/api/api.go`, `internal/install/screen/styled.go`, `internal/atomicfile`. Stored: nothing.
Dependencies: none. Looked at and left, with the reason: `errgroup` in `cmd/duq` (the agent's clean end must stop
the servers and the shutdown is ordered, so no line is saved); `rand.Text` (the store key and a node's key must be
hexadecimal, and the bridge's token would drop from 256 bits to 128); the SDK's `RequireBearerToken` (it needs the
same comparison in a closure and refuses a token without an expiry); a gRPC status in place of `Failure` (a
message of the engine's own service, kept by `A-16`); `renameio` (a dependency for thirty lines); a parser of image
references (the configuration states that the image ends in a tag); a YAML library in the Antigravity adapter.
