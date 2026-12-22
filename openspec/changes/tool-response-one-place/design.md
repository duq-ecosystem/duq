## Context

`native.runToolCalls` runs the tool calls of the model's message and appends, for each, the message the provider is
sent next; `native.replayToolMessage` writes the same exchange again from the parts of a journaled message, in every
later turn. Both wrote `message{Role: "tool", ToolCallID: ..., Content: ...}` themselves, and `runToolCalls` a third
time for a tool that is not offered.

## What the protocol says of a tool message

The reference of the chat completion names three fields of a tool message, `role`, `content` and `tool_call_id`
(DeepSeek, the provider the adapter is configured for by default,
<https://api-docs.deepseek.com/api/create-chat-completion>). None says that the tool failed, so it is told in the
content.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `native.toolMessage` | New, in `wire.go`: the provider's message of a tool's result for a call's identifier | D-1 |
| `native.errorMark` | New, in `wire.go`: the line an error's content begins with | D-2 |
| `native.runToolCalls` | Calls `toolMessage` for a tool that ran and for `tools.UnknownTool` | D-1 |
| `native.replayToolMessage` | Calls `toolMessage` for a response part | D-1 |

## Decisions

- **D-1 One function writes the message of a tool's response.** `toolMessage(id, result)` takes a `tools.Result`:
  the call after a tool has one, the unknown tool is one, and the replay makes one of a part's `Content` and
  `IsError`. The call and the replay cannot differ, so the prefix of a request stays equal between turns.

  *Rejected:* the mark added where a result is made, in `runToolCalls`, and again in the replay: the rule in two
  places, which is the defect.

  *Rejected:* the mark written into the part's content, so that the journal holds it: one fact kept twice, beside
  `is_error`, and the other engines would read a mark of the native one.

- **D-2 The mark is the line `[tool error]`.** The content of an error result is `[tool error]`, a line break and
  the tool's content. It reads as the marks the core writes for the model elsewhere, a bracketed line before the
  text (`[approved tool ...: error]` of an approved call's outcome).

  *Rejected:* the content wrapped in JSON or in a tag, as the transcript of a CLI does: it would change every
  successful response too, and the provider's models are trained on the tool's text as the content.

## Risks

- A tool whose result begins with `[tool error]` reads as failed. A tool can only make its own result look failed,
  never a failure look well.
