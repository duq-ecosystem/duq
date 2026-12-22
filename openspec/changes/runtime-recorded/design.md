## Context

`internal/engine/antigravity` talks to the Antigravity CLI in the Agent Client Protocol over the runtime's standard
input and output. Its tests answered it through `acpAgent`, an agent of the test built on the ACP library, whose
streams were written from what the code expects. Nothing kept what the runtime really writes: no log of Duq or of
the runtime holds an ACP message whole.

`call.answer` gave a prompt that ended without usage the text of its last message chunk as `The Antigravity CLI
said: …`, on the supposition that the runtime writes what failed as the last chunk. The runtime ended by `SIGTERM`
writes no such chunk; the last chunk is the model's.

## How the recordings were taken

On the production installation, engine `antigravity`, Antigravity CLI 1.5.32 (the version the runtime names in its
answer to `initialize`), on 22.12.2026. `strace` was installed on the host for the time of the recording, attached
to the process `duq engine` of the service `engine` and to its children (`strace -f -p <pid> -e trace=read,write -xx
-y -s 1000000`), and removed with its trace afterwards. The runtime's lines are the writes to the two pipes between
`duq engine` and the runtime; the calls of a tool are the runtime's `POST /mcp` requests with the method
`tools/call` on its loopback connection to the bridge. Each case was sent as a message of the owner's chat. No
program of Duq and no program of the recording spoke to the runtime.

| Recording | How it was produced | What it holds |
|---|---|---|
| `answer` | The first message after a turn that failed | `initialize`, `session/new`, `session/set_config_option`, a prompt with the history, one model call |
| `load` | `docker compose restart engine`, then a message | `session/load` of a kept session: the runtime replays the session as `session/update` before its answer; a prompt of one model call |
| `lost` | The service stopped, the session's file of the runtime moved aside, the service started, a message; the file put back | `session/load` answered with the error -32002, `session/new`, a prompt with the history, a thought chunk and a message chunk |
| `tool` | `List the connected servers and say ready after the list.` | Two model calls, `session/request_permission` for `mcp_duq_connectors_list`, the call of `connectors_list` through the bridge, the usage updates |
| `card` | A question for a tool of a connected server, the approval card approved in the chat | `mcp_duq_tool_call`, its call through the bridge, and the next prompt of the session, which holds the tool's result |
| `terminated` | `kill <pid of the runtime>` (`SIGTERM`) from the host while an essay was written | 55 message chunks, then the answer `end_turn` without usage |
| `terminated-thinking` | The same, before the first word of the answer | One thought chunk, then the answer `end_turn` without usage |
| `failed` | The outgoing TCP of the service `engine` rejected on the host after an answered prompt, until the turn failed | The chunk `\n⚠ There was a network issue connecting to the server, please try again.\n`, then the answer `end_turn` without usage, 147 seconds after the prompt |

Stripped before the files were written: the bridge's bearer value (`Bearer <token>`), the bridge's address
(`http://<bridge>/mcp`), the directory of the session in the `_meta` of a tool call (`<session directory>`), the name
of the account's tier in the answer to a session request (`<tier>`), the history Duq gave the runtime (one marker
inside `<conversation_history>`), and in `load` the messages of the session that were sent before the recording
(`<a message of the history>`). The recordings hold no e-mail address, host name or IP address.

## What the recordings show

Confirmed, with the recording:

- The runtime names a tool of Duq's server `mcp_duq_<tool>` in `session/request_permission` (`toolCall.name`) and
  calls it through the bridge under the tool's own name; it asks permission for every such call, with the options
  `allow` (`allow_once`) and `deny` (`reject_once`) (`tool`, `card`).
- The session request alone gives the runtime Duq's server: `session/new` and `session/load` name it, and the call
  arrives at the bridge (`tool`, `card`).
- After each model call the runtime sends a `usage_update` whose `_meta.antigravity.turnUsage` holds the prompt's
  counts so far; the answer to the prompt holds the last of them. The usage update before the first model call has
  no `_meta` (`tool`, `card`, `load`).
- The runtime's `inputTokens` leave out its `cachedReadTokens`: `totalTokens` is the input, the output and the cache
  reads together (every answered prompt).
- A session the runtime does not have: the error -32002 `Session not found: <id>` to `session/load` (`lost`).
- While it loads a session the runtime replays its messages as `session/update` before it answers `session/load`,
  outside any prompt (`load`, `tool`, `card`, `terminated-thinking`).
- The runtime ended by `SIGTERM` during a prompt answers it `{"stopReason":"end_turn"}` without usage and writes
  nothing about a failure (`terminated`, `terminated-thinking`).
- A model request the runtime gives up is told as one message chunk, `\n⚠ <words>\n`, and an answer `end_turn`
  without usage and without a usage update (`failed`).

Contradicted, and corrected in the delta and the code:

- "When the runtime's model request fails, the runtime writes what failed as the last message chunk", read as: the
  last chunk of a prompt without usage is the runtime's. In `terminated` it is the model's text. The runtime's own
  chunk is the one that begins with `⚠`.

Not measured, and stated by no requirement of this change as a fact of the runtime:

- That the runtime's input leaves out its cache writes. `cachedWriteTokens` is 0 in every recorded answer, the
  first call of a new session included; the addition of it is removed from the adapter and from `prompt-cache`.
- The text `agent executor error: … Bad Gateway` and the words `quota exceeded` of the earlier scenarios.
- A usage without `cachedReadTokens`: every recorded usage holds the field.
- A session request answered -32000 by a signed-out runtime: the sign-in of production was not touched. The
  requirement states what the adapter does with that code, and its scenario is verified on production.
- The stop reasons `max_tokens` and `refusal`, a permission request for a built-in tool of the runtime, and a model
  call that writes text and then calls a tool. The adapter's handling of each is the ACP's own vocabulary and the
  rule of `A-12`; their tests keep their hand-written streams.
- What the runtime ended by `SIGTERM` does after its answer: the adapter stops it within milliseconds of an answer
  without usage, so its own exit is not in the recording.
- A failure of the runtime's model request other than a cut network.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `internal/engine/antigravity/testdata/<case>.jsonl` | New: the eight recordings | D-1 |
| `replay`, `replayed` of `replay_test.go` | New, tests only: the runtime of a test that plays a recording through `processtest.Awaiting` and `processtest.Bridge` | D-2 |
| `failureMark` of `runtime.go` | New constant `⚠`; `call.answer` adds the last chunk to the error only when it begins with it | D-3 |
| `usage` of `runtime.go` | No longer adds `CachedWriteTokens` | D-4 |
| `antigravity_test.go` | The tests a replay replaces go: the usage table, the three cases of a prompt without usage, the lost session, the chunks as reports | D-2 |

Libraries, unchanged: `github.com/coder/acp-go-sdk` (the adapter's side of ACP; `go doc` of `PromptResponse`,
`SessionNotification`, `McpServer`), `github.com/modelcontextprotocol/go-sdk/mcp` (the replay's call of a tool, through
`processtest.Bridge.Connect`).

## Decisions

- **D-1 A recording is a file of lines, one JSON value a line.** The first line is
  `{"runtime":"Antigravity CLI","version":"1.5.32"}`. Every other line is `{"from":"duq"|"runtime","message":<the
  JSON-RPC message>}`, and a call of a tool is `{"from":"runtime","to":"bridge","message":<the MCP request>}`. The
  order is the order of the writes. Nothing else is kept: no time, no process identifier.

- **D-2 The replay is the runtime of the test's process.** `replayed` builds the engine as the other tests do, with
  `processtest.Spawn`, `processtest.Awaiting` and `processtest.Bridge`. For each line in turn the replay reads one
  message of the adapter and compares it with a line from `duq` (identifier and method of a request; the whole value
  of an answer to the runtime's request), writes a line from `runtime`, or calls the tool of a line to `bridge`
  through the server the adapter's session request named. A message that differs fails the test and ends the
  runtime's output. The recorded order is one the adapter and the runtime really produced, and what the adapter
  sends depends only on what it has received, so playing the lines in turn needs no clock and no wait. The
  parameters of a request are not compared: they hold the bearer value, the address and the test's own prompt.

  *Rejected:* replaying through the ACP library's agent side, as `acpAgent` does: it would decode and encode the
  runtime's lines again, and what the library does not model of them would be lost or reshaped. The lines are written as they were recorded.

  `acpAgent` stays for the suite of the engine port (`enginetest.Contract`), which plays scripts, and for the tests
  of what no recording holds.

- **D-3 The runtime's report is told by its mark.** `⚠` begins the chunk in which the runtime writes that it gave
  the model request up; a chunk of the model's answer in the same place of the stream has no mark, and nothing else
  in the two streams tells them apart: both are `agent_message_chunk` updates followed by `end_turn` without usage.

  *Rejected:* telling nothing but `the engine reported no usage.` in both cases: the runtime's sentence is the only
  word of the cause the owner can get. *Rejected:* a wait for the runtime's exit to tell an ended runtime from a
  failed request: a timer the change does not need.

- **D-4 The cache writes are not added.** See "Not measured". Were the runtime to report cache writes apart from its
  input, the input of that call would be reported lower by them; a recording of such a call would bring the
  addition back with its evidence.

## Risks

- The mark is the runtime's wording. A version that writes its report otherwise is told as the bare
  `the engine reported no usage.`, which is true and names no cause. A recording of the new version shows it.
- A recording ages with the runtime. Its first line names the version; a new version of the CLI on production is
  recorded again before a fact of it is relied on.
