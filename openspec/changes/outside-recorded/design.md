## Context

The audit of 22.12.2026 names one origin for nine findings: an outside system is assumed, not recorded. The fix of the
origin is the one `runtime-recorded` made for the Antigravity adapter: what the outside system really writes is kept
under `testdata/`, the tests replay it, and a branch no recorded line reaches is deleted.

This change was written without a sign-in to any service: no token of a subscription, no key of a model provider, no
token of a bot, nothing changed on a server. It therefore sorts the nine findings by what each needs.

| Finding | What it is | State |
|---|---|---|
| F19 | A tool call index of the provider past the calls | Closed by `outside-values-checked`, from the provider's documentation |
| F34, F173 | What the model reads of a resource, a link, structured content | Closed by `tool-result-content`, from the MCP specification |
| F53 | The paths of the node's unit | Here: systemd read the unit (D-1) |
| F193 | A usage update without counts | Here, the half the recordings of `runtime-recorded` settle (D-2); the rest is the owner's decision |
| F84 | Outcomes of the CLI's result line without a test | Here for what a CLI without a sign-in writes (D-3); the rest waits for recordings |
| F48 | An error of an assistant line kept though the CLI repeats the call | Here from the vendor's documentation (D-4); the rest waits for recordings |
| F46 | A changed list of tools on a kept CLI | Waits for a recording |
| F141 | Tasks 1.1, 1.3, 12.3, 12.8 of `runtime-contract` | Wait for recordings |
| F44 | What Telegram takes for a fence | Waits for Telegram's answer |

## What was read

### systemd

systemd 255 (255.4-1ubuntu8.19) on the development machine, on 22.12.2026. Two readings.

`systemd-analyze verify --root=<root>` of the unit, the root holding `/opt/my duq %h/.env`, an executable
`/opt/my duq %h/duq-node` and the targets the unit names:

| Unit's lines | What systemd reported |
|---|---|
| `EnvironmentFile=/opt/my duq %h/.env`, `ExecStart=/opt/my duq %h/duq-node` (as the code wrote them) | `duq-node.service: Command /opt/my is not executable: No such file or directory` |
| `EnvironmentFile=/opt/my duq %%h/.env`, `ExecStart="/opt/my duq %%h/duq-node"` | nothing |

Transient units of the user's service manager (`$XDG_RUNTIME_DIR/systemd/user`, removed afterwards), each started
once, with `systemctl --user show -p ExecStart -p EnvironmentFiles`, for a directory `<dir>/my duq %h`:

| Written | What systemd read | Started |
|---|---|---|
| Both paths raw | `argv[]=<dir>/my duq <home>/duq-node`, path `<dir>/my`; `EnvironmentFiles=<dir>/my duq <home>/.env` | no |
| `%` doubled in both | `EnvironmentFiles=<dir>/my duq %h/.env`, the right file; `ExecStart` still split at the space | no |
| `%` doubled, the executable in double quotes | both paths as they are | yes, with the variable of the file |
| The same, `EnvironmentFile=` in double quotes too | `EnvironmentFile= path is not absolute, ignoring` | yes, without the variable |
| The executable quoted, its `$` doubled | the executable is read with `$$`: a dollar sign of the executable is not a variable | no |
| The executable quoted, a `"`, a `'` or a `\` in it, escaped by systemd.syntax(7) | `Executable name contains special characters: <the path as it is>`; the unit has a bad setting | no |

The manual of the same systemd says the same: `%%` is a single percent sign (systemd.unit(5), "Specifiers"); double
quotes wrap a whole item and C-style escapes are supported (systemd.syntax(7), "Quoting"); a command line "is
unquoted using the rules described in Quoting", and "the command to execute may contain spaces, but control characters
are not allowed" (systemd.service(5), "Command lines",
<https://www.freedesktop.org/software/systemd/man/latest/systemd.service.html>).

### The Claude Code CLI

Claude Code CLI 2.1.335 on the development machine, on 22.12.2026, run as `internal/engine/claude` runs it: the
arguments of `arguments`, the environment of `command` and nothing else of the machine's environment, no token, a
directory of its own as `CLAUDE_CONFIG_DIR`, one user line of the text `hi` on its input. The CLI of the production
installation is whatever the vendor's installer served when it was installed; the two are not bound.

| Recording | How it was produced | What the CLI wrote |
|---|---|---|
| `no-credential` | `--session-id <a new identifier>` | `system`/`init`; `system`/`status`; an assistant line of the model `<synthetic>` with the text `Not logged in · Please run /login` and `"error":"authentication_failed"`; a result line with `"is_error":true`, `"subtype":"success"`, `"result":"Not logged in · Please run /login"`, `"api_error":"no_credential"`, `"terminal_reason":"api_error"`. Exit 1 |
| `lost` | `--resume <an identifier the CLI does not have>` | One result line: `"subtype":"error_during_execution"`, `"is_error":true`, `"errors":["No conversation found with session ID: …"]`, `"startup_failure_reason":"resume_target_not_found"`. Exit 1 |

Read and not kept, because the CLI wrote no line: `--session-id` with an identifier already in use writes `Error:
Session ID … is already in use.` to the standard error, nothing to the output, and exits with 1. The adapter tells
that as `the Claude CLI exited without a result.`

The directory of the recording is written as `/var/lib/duq/engine` in the kept lines; nothing else is changed.

What the vendor documents and no recording holds yet:

- A call the CLI repeats is announced by a line `{"type":"system","subtype":"api_retry",…,"error":"<category>"}`
  before each repetition (<https://code.claude.com/docs/en/headless#handle-api-retries>). The assistant message
  carries the category when the failure ends the turn
  (<https://code.claude.com/docs/en/agent-sdk/typescript#sdkassistantmessage>): "When an HTTP 529 ends the turn, the
  assistant message carries `'server_error'`".
- A result line of the subtype `success` holds `result`, one of the other subtypes holds `errors`
  (<https://code.claude.com/docs/en/agent-sdk/typescript#sdkresultmessage>). Both forms are in the two recordings.
- With `-p`, the CLI "refreshes only the tool list" when an MCP server sends `list_changed`
  (<https://code.claude.com/docs/en/mcp#dynamic-tool-updates>). When, relative to the next prompt, is not said.

### Telegram

The Bot API says of the Markdown of a rich message only: "Rich Markdown is compatible with GitHub Flavored Markdown
where possible" (<https://core.telegram.org/bots/api#rich-message-formatting-options>), and shows one fence, of three
backticks at the start of a line. An indented fence, `~~~` and a fence of four backticks are not stated.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `host.unitText` | New: the unit's text as a function of its two paths; `InstallUnit` writes what it returns | D-1 |
| `antigravity.call.unread`, `errNoTurnUsage` | New: the error of a usage update the counts could not be read from; `call.answer` returns it | D-2 |
| `antigravity.runtime.SessionUpdate` | `turnUsage` is read as a pointer | D-2 |
| `internal/node/host/testdata/odd-paths.service` | New: the unit systemd read | D-1 |
| `internal/engine/claude/testdata/{lost,no-credential}.jsonl` | New: the CLI's output of two cases | D-3 |
| `recorded` in the tests of `internal/engine/claude` | New: the lines of a recording after the line of its version | D-3 |

`internal/node/host` imports `strconv` of the standard library; nothing else is imported anew.

## Decisions

- **D-1 A path is written in systemd's grammar, by one function.** `unitText(envFile, executable)` doubles `%` in
  both paths, writes the environment file whole and unquoted, and writes the executable with `strconv.Quote`: its
  double quotes and its escapes (`\\`, `\"`, `\n`, `\t`, `\xNN`, `\uNNNN`, `\UNNNNNNNN`) are all of the table of
  systemd.syntax(7), so no escaping is written by hand. A dollar sign is not doubled: systemd reads the executable
  with it as it is. Considered and not taken: refusing a directory with such a character (a rule on where Duq may be
  installed that no spec names, over the place that wrote the text wrongly); quoting the executable only when it
  holds a space (two forms of one line).
- **D-2 A usage update that names no counts fails the step.** The ACP library gives the error of a notification's
  handler to its log and to nobody else (`acp-go-sdk` v0.20.0, `connection.go`: "Notification: no response is sent;
  log handler errors"), so the error is also kept by the call, and `call.answer` returns it where it would report
  the usage. The same holds for an update whose value does not decode, whose error was only logged before. The step
  that fails stops its runtime, as every failed step does (`step-fails-at-once`). Not taken: counting an update only
  when its counts differ from the last, which the audit proposed: no recording holds a repeated update, and it would
  be a deduplication over one nobody has seen.
- **D-3 The Claude adapter's recordings are the CLI's output, line by line.** A first line `{"runtime":"Claude Code
  CLI","version":"2.1.335"}`, then the lines of the CLI. The adapter writes one line to the CLI and reads the rest,
  so a recording needs no direction marks, unlike the Antigravity ones. `TestASessionTheCLIDoesNotHaveIsReplacedByANewOne`
  replays `lost` for its first start and `TestATokenTheCLIRefusesIsRemovedAndTheEngineSignedOut` replays
  `no-credential`; the lines written by hand for the two are deleted. `no-credential` is a CLI given no token, not a
  CLI whose token was refused: it is where the CLI names `authentication_failed` without a sign-in, and the adapter
  reads that field alone. The stream of a refused token is in the list below.
- **D-4 The repeated call of F48 is answered by the documentation, and has a test.** The finding supposes an
  assistant line with an error, a repetition inside the CLI, and a good result told as the failure. The vendor
  documents the repetition as a `system` line, which the adapter does not read as a failure, and the assistant
  message with an error as the end of the turn; the recording `no-credential` shows that end: the assistant line,
  then a result with `is_error`. The test writes the `api_retry` line by hand from the documented fields, with the
  category `rate_limit`, and names the page. The code does not change. Whether the result line of a refused token or
  of a reached limit names the kind by itself, so that the variable `failure` could go, waits for their recordings.

## Recordings this change could not take

Each needs a signed-in CLI, a key, a bot's token or the production installation. For each: where, the command, and
what to keep. `<run>` below is this command, in an empty directory, on a machine whose Claude Code CLI is signed in
to the subscription and is of the version of the production installation (`claude --version` in the service
`engine`), with the model of `claude` in `internal/models/models.json`:

```
printf '%s\n' '{"type":"user","message":{"role":"user","content":[{"type":"text","text":"<prompt>"}]},"parent_tool_use_id":null}' |
  env DISABLE_AUTO_COMPACT=1 CLAUDE_CODE_DISABLE_AUTO_MEMORY=1 DISABLE_AUTOUPDATER=1 <variables> \
  claude -p --input-format stream-json --output-format stream-json --verbose --include-partial-messages \
    --thinking-display summarized --model <model> --system-prompt system --tools "" --setting-sources "" \
    --strict-mcp-config --disable-slash-commands <--session-id <new UUID> | --resume <session>> > <case>.jsonl
```

The output is kept whole as `internal/engine/claude/testdata/<case>.jsonl` after the line of the version; the
directory is written as the engine's, and a line is searched for the token before it is kept.

| Finding | Case | Where and how | What to keep and read |
|---|---|---|---|
| F141 (1.1) | `answer` | `<run>`, prompt `hi`, `--session-id` | The whole output. Read: a `stream_event` of `message_start` whose `message.usage` holds `input_tokens`, `cache_creation_input_tokens`, `cache_read_input_tokens`; one of `message_delta` whose `usage` holds `output_tokens`; the result line |
| F141 (12.8) | `resumed` | `<run>`, prompt `again`, `--resume <the session of answer>` | The whole output. Read: `cache_read_input_tokens` of `message_start` above zero |
| F141 (12.3, claude) | `tool` | Production on `claude`, `strace -f -p <pid of duq engine> -e trace=read,write -xx -y -s 1000000` as `runtime-recorded` did, then the message `List the connected servers and say ready after the list.`; `strace` and its trace removed afterwards | The CLI's lines of the turn: two `message_start`, the `tool_use` block between them. And `select data from events where type = 'model.replied' order by seq desc limit 1`: `input_tokens` is the second call's |
| F141 (1.3, 12.3, native) | none: two numbers | Production on `native`: the same message, then `hello`; the same query with `limit 2` | `input_tokens` and `cache_read_input_tokens` of the two events |
| F84 | `cut` | `<run>`, variables `CLAUDE_CODE_MAX_OUTPUT_TOKENS=32`, prompt `Count from 1 to 500, one number a line.` | The whole output. Read: `stop_reason` and `is_error` of the result line, and whether an assistant line names `max_output_tokens` or the CLI goes on by itself |
| F84, F48 | `unreachable` | `<run>`, variables `HTTPS_PROXY=http://127.0.0.1:9`, prompt `hi`; it ends after the CLI's own repetitions | The whole output. Read: the `system`/`api_retry` lines, the last assistant line's `error`, and the result line: `is_error`, `result` or `errors`. It is the failed result of `the Claude CLI failed: <text>` |
| F48 | `refused-token` | `<run>` with `CLAUDE_CONFIG_DIR=<an empty directory>` and `CLAUDE_CODE_OAUTH_TOKEN=<a value of the token's form that is no token>`, prompt `hi`. It needs no sign-in | The whole output. Read: the assistant line's `error`; the result line's `is_error`, `api_error`, `api_error_status`. If the result names the kind, `failure` and its case go |
| F48 | `limit` | No command reaches a limit. When the subscription is at its limit: `<run>`, prompt `hi` | The whole output. Read: as `refused-token`, and whether `system`/`api_retry` lines with `usage_limit` come first |
| F84 | `refusal` | No command of this change makes the model refuse. When a turn on production fails with the refusal's error, the `strace` of `tool` on the next such message | The CLI's lines. Read: a `system` line of the subtype `model_refusal_no_fallback`, and `stop_reason` of the result line |
| F46 | `tools-changed` | Production on `claude` with no server connected, `strace` as for `tool`. Send `hello`; then `/connect <a server>`; as soon as it answers, send `Name every tool you have.` | The CLI's `POST /mcp` requests of the method `tools/list` on its loopback connection, the user line of the last message and the `message_start` after it, in their order; and whether the answer names `tool_search`. If the model call was made before the list was read again, the comparison of the offer moves into `process.Kept.Running` |
| Root 6 (F19 is closed) | `two-calls` | Any machine, the key of the model provider in `$KEY`: `curl -sN <the provider's URL>/chat/completions -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{"model":"<model of native>","stream":true,"stream_options":{"include_usage":true},"tools":[<two functions without parameters, a and b>],"messages":[{"role":"user","content":"Call the tools a and b at once."}]}'` | Every `data:` line. Read: `index`, `id` and the order of the pieces of `tool_calls`, and the last chunk's `usage`. Kept under `internal/engine/native/testdata/` |
| F44 | `fences` | Any machine, the bot's token in `$TOKEN`: three calls of `curl -s https://api.telegram.org/bot$TOKEN/sendRichMessage --data-urlencode chat_id=<the owner's chat> --data-urlencode rich_message@<case>.json`, the Markdown of each case: a fence of three backticks indented by three spaces inside a list item; a block fenced by `~~~`; a block fenced by four backticks that holds a line of three | The `result.rich_message.blocks` of each answer, which is how Telegram parsed the text, and a screenshot of the three messages in the chat |
| F53 | none | Production, after the deployment: the scenario `The node installed again starts under its unit`, and `systemd --version` | The version of the server's systemd beside the recorded one |

F193 needs no recording but a decision of the owner: whether a vendor's runtime is installed at the version its
recordings were read from.

## Risks

- A recording of the CLI 2.1.335 says nothing of a later CLI. The first line of each file names the version; the
  installer still takes the version the vendor serves.
- The unit of an installation in an ordinary directory changes its text (the executable in quotes) at the next
  `duq-node install`. systemd read that form and started it; the production scenario checks it on the server's
  systemd.
- An Antigravity runtime that begins to send a usage update with `_meta.antigravity` and no `turnUsage` fails every
  step until the adapter follows it. Before, its usage was silently wrong.
