## Why

On the engine `native` the model is not told that a tool failed. The provider's message of a tool's response was
written in three places of the adapter: for a tool that ran and for a tool that is not offered in `runToolCalls`, and
for the replayed history in `replayToolMessage`. Each wrote the role, the call's identifier and the content, and
none wrote whether the response is an error: the chat completion protocol has no field for it. The engines `claude`
and `antigravity` tell it, by `is_error="true"` of `internal/engine/transcript` and by `IsError` of the MCP result.
One rule, "a failed tool is told to the model as failed", lived in two engines of three, and the third had three
places to put it in.

The model may then take the text of a failure for the tool's result.

## What Changes

- The provider's message of a tool's response is built by one function of the adapter, `toolMessage`, from the
  call's identifier and the tool's result. The three literals are deleted; their three places call it.
- The content of a response that is an error begins with the line `[tool error]`, then the content as the tool gave
  it. A response that is no error is sent as before.
- The call that follows a tool and the history replayed in a later turn send the same message, since one function
  writes both: the request of a turn still begins with the request of the turn before (`prompt-cache`).
- A tool the request does not offer is answered with the same mark: `tools.UnknownTool` is an error result.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-native`: what the provider is sent of a tool's response that is an error.

## Requirements of open changes this change builds on

- `runtime-contract`, `A tool the request does not offer is refused to the model`: the requirement stays as it is.
  Its scenario `Pipeline: The native engine tells the model the tool is unknown` quoted the content of the tool
  message; the quotation in that change's delta now holds the mark, one line of it changed with this change.

## Impact

Code: `internal/engine/native/wire.go` (`toolMessage`, `errorMark`, `replayToolMessage` calls it),
`internal/engine/native/native.go` (`runToolCalls` calls it twice).

Stored: nothing. The journal keeps a tool's response as before, its content and `is_error`; the mark is written
when a request is built.

Dependencies: none added, none removed.

Deliberately absent:

- No change of `internal/dialog`, of `internal/engine/transcript` or of the MCP bridge: each already carries whether
  a response is an error.
- No change of the text of any tool's error.
- No escaping of a tool's content: a tool whose own result begins with `[tool error]` reads to the model as a failed
  one. A result that is an error can never read as a success, which is the defect this change removes.
- No rewriting of the journal: a response journaled as an error before this change is replayed with the mark from
  the first request after the deployment, which reads the provider's prompt cache anew once.
