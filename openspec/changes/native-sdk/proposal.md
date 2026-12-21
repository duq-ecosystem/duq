## Why

The native adapter writes by hand what the provider's protocol already has a maintained client for: the request and
response types of chat completions, the reading of the event stream, the merging of the deltas of a tool call, the
HTTP call and its errors. `AGENTS.md` asks for a maintained library where one exists. The owner allowed the
dependency.

## What Changes

- The native adapter calls the provider through `github.com/openai/openai-go/v4`: its streaming chat completion, its
  accumulator of the chunks, its error with the HTTP status. The adapter keeps only the conversion of a conversation
  into the library's parameters and of the accumulated completion into a reply, and the fields the provider adds to
  the protocol (`reasoning_content`, the count of cached tokens), read and sent through the library's extra fields.
- The library retries nothing: it is built with no retries, and with the transport of the configuration.
- Nothing the owner observes changes: the same answers, the same named refusals, the same reports while a message
  is written.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-native`: the provider is called through the maintained client of its protocol.

## Impact

Code: `internal/engine/native` (`wire.go`, `stream.go`, `native.go`, `signin.go`), `.golangci.yaml` (the library is
allowed in `internal/engine/native` only), `go.mod`, `AGENTS.md`, `docs/architecture.md`. Dependencies:
`github.com/openai/openai-go/v4`, new; its module graph adds indirect modules to `go.sum`. Stored: nothing. Absent on
purpose: a retry, a second provider, a change of the model table.
