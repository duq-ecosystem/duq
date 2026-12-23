## Context

`internal/engine/claude` starts the Claude Code CLI with `-p` and the stream-json protocol, writes one user line a
step to its input and reads its output line by line. `outside-recorded` kept two outputs of a CLI without a sign-in
and listed the recordings it could not take. This change takes those a signed-in CLI gives when it is run apart from
the core.

## How the recordings were taken

On the production installation, on 23.12.2026, Claude Code CLI 2.1.356 (`claude_code_version` of the CLI's first
line), with the subscription token the installation keeps. Each case is one process of the CLI in a new one-off
container of the service `engine` (`docker compose --profile runtime run --rm -T --no-deps --entrypoint
/opt/duq/engine/runtime -w /var/lib/duq/engine/claude/work engine <arguments>`), so with the image, the user, the
network and the capabilities of the service. Nothing of the installation was changed: no running container was
stopped or started, and `.env` was not edited.

- The arguments are those of `arguments` in `process.go` for a step without tools: `-p --input-format stream-json
  --output-format stream-json --verbose --include-partial-messages --thinking-display summarized --model
  claude-opus-5-5 --system-prompt <text> --tools "" --setting-sources "" --strict-mcp-config
  --disable-slash-commands`, then `--session-id <a new UUID>` or `--resume <session>`. The system text was `You
  answer with exactly the words asked for.`
- The variables are those of `command` in `claude.go`: `HOME=/var/lib/duq/engine`,
  `CLAUDE_CONFIG_DIR=/var/lib/duq/engine/claude`, `DISABLE_AUTO_COMPACT=1`, `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`,
  `DISABLE_AUTOUPDATER=1`, `CLAUDE_CODE_OAUTH_TOKEN` (given to the container from the file `credential` of the
  engine's directory, never printed), and the image's `PATH`. The container also holds the variables `DUQ_ENGINE*`
  of the service, which the adapter does not give the CLI.
- `/var/lib/duq/engine` of the one-off container was an empty directory of the host made for the recording and
  removed after it, in place of the service's volume, so that the CLI of the recording wrote nothing into the
  directory of the installation's CLI. The executable was the host's Claude Code CLI, mounted read-only.
- Each user line is the line `send` writes: `{"type":"user","message":{"role":"user","content":[{"type":"text",
  "text":"<prompt>"}]},"parent_tool_use_id":null}`.

| Recording | How it was produced | What the CLI wrote |
|---|---|---|
| `answer` | `--session-id`, the prompt `Say the word one.`; five seconds after the result the input was closed | `system`/`init`, `system`/`status`, the events of one model call, an `assistant` line, a `rate_limit_event` line, the result. Nothing after the result; exit 0 at the end of the input |
| `kept` | `--session-id`, `Say the word one.`, and five seconds after its result `Say the word two.` to the same process | The lines of two answered calls in one process. The second begins with `system`/`init` and `system`/`status` again and holds a thinking block with `system`/`thinking_tokens` lines; each call has a result of its own |
| `resumed` | A new process with `--resume <the session of answer>`, `Say the word two.` | As an answered call, with a thinking block; the result names the session of `answer` |
| `lost` | `--resume <a UUID the CLI does not have>`, one user line | One result line: `"subtype":"error_during_execution"`, `"is_error":true`, `"errors":["No conversation found with session ID: …"]`, `"startup_failure_reason":"resume_target_not_found"`. The same sentence on the standard error; exit 1 |
| `terminated` | `--session-id`, `Write an essay of six hundred words about tea.`; two seconds after the first text piece, `docker kill --signal TERM` of the container, whose first process is the CLI | The events up to the signal and nothing more: no `message_delta`, no result. Exit 143 within a second |

Removed before the files were written, each in place, the rest of every line byte for byte as the CLI wrote it: the
identifiers of the provider's messages and requests (`msg_<n>`, `req_<n>`), the signature of a thinking block
(`<signature>`), the identifier of a usage scope in `rate_limit_event` (`<scope>`), and the utilization of the
subscription's limits there (`0`). The recordings hold no token, no e-mail address, no account or organization
identifier, no host name and no IP address; the session and line identifiers are random UUIDs of the CLI.

## What the recordings show

Confirmed, with the recording:

- A `stream_event` of `message_start` holds `message.usage` with `input_tokens`, `cache_creation_input_tokens`,
  `cache_read_input_tokens` and `output_tokens`; one of `message_delta` holds `usage.output_tokens`, the count of
  the whole call (every answered call).
- The result line of an answered call holds `"is_error":false`, `"stop_reason":"end_turn"`, `result` and
  `session_id`; its first key is not `type` (every answered call).
- A thinking block starts with `content_block_start` of the type `thinking`, and its text comes in `thinking_delta`
  pieces between `system`/`thinking_tokens` lines (`kept`, `resumed`, `terminated`).
- A kept process answers a second user line of its session; the lines between the two results are of types the
  adapter passes over (`kept`).
- A resumed session is answered in the same session identifier (`resumed`).
- A session the CLI does not have: the result line the adapter reads, unchanged from the CLI 2.1.335 (`lost`).
- The CLI ended by `SIGTERM` writes no result: the step is told as `the Claude CLI exited without a result.`
  (`terminated`).

Contradicted: nothing the adapter reads.

Not measured:

- A cache read above zero: `cache_read_input_tokens` is 0 in every recorded call, the resumed one included.
- A tool use, a refused token, a usage limit, `max_tokens`, a refusal, a failed result, an `api_retry` line.
- The CLI ended by `SIGTERM` as a child of `duq engine`: in the recording it is the first process of its container,
  where it ended with the signal's status within a second.

## Structure

No package, port, table, variable or library is added, and no file of the working code changes.

| Name | What changes |
|---|---|
| `testdata/{answer,kept,resumed,terminated}.jsonl` | New |
| `testdata/lost.jsonl` | Replaced by the signed-in CLI's |
| `replay_test.go` | New: the three tests of the recordings |
| `play` of `contract_test.go` | Builds the stream of a script from the lines of `resumed` (`line`, `inner`, `counts`) |
| `result` of `process_test.go` | Goes; `writing` is the start of a process whose output the test ends |

## Risks

- A recording ages with the CLI: the installer takes the version the vendor serves. The first line of each file
  names the version recorded.
