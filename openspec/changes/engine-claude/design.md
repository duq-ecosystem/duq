## Context

There is no Go Agent SDK. The official Python and TypeScript SDKs start the Claude Code CLI as a child process and
speak its stream-json protocol; the vendor's documentation names the same way for other languages (`claude -p`). The
facts below come from that documentation (read on 2026-12-16), from the archived project's Claude adapter (read line
by line) and from four real runs of `claude` 2.1.335, recorded in `test/doubles/claude/testdata`:

- A run with `-p --input-format stream-json --output-format stream-json --verbose` reads one JSON line per user
  message and writes one JSON line per event: `system` (`subtype: init`), `assistant` (one content block per line:
  `text`, `thinking` or `tool_use`), `rate_limit_event`, and one `result`.
- `result` carries `subtype`, `is_error`, `result` (the text), `stop_reason` (`end_turn`, `max_tokens`, `refusal`),
  `session_id` and `usage` (`input_tokens`, `cache_creation_input_tokens`, `cache_read_input_tokens`,
  `output_tokens`).
- `--session-id <uuid>` names a new session, `--resume <uuid>` continues one, also in a new process. A session the
  CLI does not have ends the run with the status 1 and a `result` whose `startup_failure_reason` is
  `resume_target_not_found`.
- A signed-out CLI writes an `assistant` line with `error: "authentication_failed"` and a `result` with
  `is_error: true`, and exits with 1. `claude auth status` exits with 0 when signed in and with 1 when not.
- `--tools ""` leaves no tool, `--system-prompt` replaces the CLI's system text, `--setting-sources ""`,
  `--strict-mcp-config` and `--disable-slash-commands` leave no settings, MCP servers or skills. The run above cost
  about 630 input tokens with a one-line system text.
- The executable needs glibc only; the core's image has it.

The vendor's terms (Legal and compliance, "Authentication and credential use") ask developers of products to use API
keys and forbid collecting or passing on subscription credentials; they allow an end user to sign in to the
unmodified CLI with their own subscription. This adapter does only the latter: the owner signs in to the unmodified
CLI on their own server, and Duq never touches the credentials.

## Goals / Non-Goals

**Goals:** a third adapter behind the unchanged port; the CLI stripped to a model call; the subscription as the only
way a step is paid.

**Non-Goals:** tools, streaming, effort, a kept process between steps, switching production.

## Decisions

### D-1 The adapter `internal/engine/claude`

`Adapter()` returns `Setup{Model: "default", Install: "curl -fsSL https://claude.ai/install.sh | bash", Executable:
".local/bin/claude"}`. `default` is the CLI's alias of the model its subscription recommends, so Duq names no model
of its own. It uses `os/exec` and `encoding/json`.

Every command of the CLI runs with the working directory `<Dir>/claude/work` (created empty, mode `0700`) and with
exactly this environment, so that no key of the core's environment reaches it:

| Variable | Value |
|---|---|
| `HOME` | `<Dir>` |
| `PATH` | the core's |
| `CLAUDE_CONFIG_DIR` | `<Dir>/claude` |
| `DISABLE_COMPACT` | `1` (the context is Duq's; the CLI does not summarise) |
| `DISABLE_UPDATES` | `1` (the executable is mounted from the host) |

`Login` runs `<Command> auth login` on the terminal of the sign-in. `SignedIn` runs `<Command> auth status`: the exit
status 0 is true, 1 is false, any other an error.

### D-2 A step

One process per step, started under the time limit of the port (`exec.CommandContext` with the context of the limit,
which kills the process; the adapter then returns `engine.ErrTimeout`). `Close` has nothing to stop.

Arguments:

```
-p --input-format stream-json --output-format stream-json --verbose --model <Model> --system-prompt <System>
--tools "" --setting-sources "" --strict-mcp-config --disable-slash-commands
```

followed by `--resume <Session>` when the request names a session, otherwise by `--session-id <new UUID>`
(`crypto/rand`, version 4). The standard input gets one line and is closed:

```
{"type":"user","message":{"role":"user","content":[{"type":"text","text":"…"}, …]},"parent_tool_use_id":null}
```

The content is the prompt of D-3. The standard error goes to the log, line by line.

Reading the standard output until it ends:

1. An `assistant` line: a `thinking` block's text is added to the reasoning; a `tool_use` block ends the step with
   `the model tried to use a tool; tools are not available yet.` and stops the process; the `error` field, when not
   empty, is remembered.
2. The `result` line, in this order:
   - `startup_failure_reason` is `resume_target_not_found`: the step is run once more as a new session. This is not a
     retry of a failure: the session is a cache, and the prompt of a new session carries the whole context.
   - the remembered error is `authentication_failed`: `engine.ErrSignedOut`;
   - the remembered error is `rate_limit`: `the Claude subscription's usage limit is reached.`;
   - `stop_reason` is `max_tokens`: `engine.ErrCutOff`; `refusal`: `engine.ErrRefused`;
   - `is_error` is true: `the Claude CLI failed: <text>`, the text being `result`, or the first of `errors`;
   - `result` is empty: `engine.ErrNoText`.
3. No `result` line before the output ends: `the Claude CLI exited without a result.`

The reply: a reasoning part when there is reasoning, then a text part with `result`; the usage with the input
`input_tokens + cache_creation_input_tokens + cache_read_input_tokens` and the output `output_tokens`; the session
`session_id`.

Alternative rejected: one process kept between steps, fed more user lines. It saves about a second of start per
step and costs a process to supervise; the session on disk already keeps the cache.

### D-3 The prompt of a session, shared

The Antigravity adapter's rule moves to the port as `engine.Prompt(req Request, fresh bool) []string`: one text per
message after the last assistant message, preceded, when `fresh`, by the summary block and the history block. Both
adapters with sessions use it; the Antigravity adapter's own copy is removed.

### D-4 The double `test/doubles/claude`

A program that stands for the CLI. It refuses, with the status 2, any arguments other than `auth status`,
`auth login`, and the arguments of D-2 in their order, and an environment that lacks a variable of D-1.

- `auth login` prints `Paste code here if prompted > `, reads a line, and with a non-empty one writes
  `$CLAUDE_CONFIG_DIR/.credentials.json`; `auth status` exits with 0 when that file exists, with 1 otherwise.
- A step without that file writes the lines of the recorded signed-out run and exits with 1.
- It keeps a session as `$CLAUDE_CONFIG_DIR/double/<session>.json`; `--resume` of one it does not have writes the
  recorded line and exits with 1; `--session-id` of one it has exits with 2.
- It writes an `init` line, then `assistant` lines and a `result` in the recorded shapes. Its answers are those of
  the Antigravity double for the same messages (`echo: X` with a `thinking` block `thinking: X`; `!history`,
  `!system`, `!tools`, `!summary`, `!usage <n>`, the summarising answer, `!unsummarisable`, `!hold <name>` with the
  FIFO in `$CLAUDE_CONFIG_DIR/double`), with the usage 2 input, 90 cache-written, 8 cache-read and 10 output tokens,
  and:

| Message | Answer |
|---|---|
| `!model` | `echo: ` and the value of `--model` |
| `!credentials` | `echo: ` and the names, joined by `,`, of the three variables of the requirement that are set, or `none` |
| `!cached` | `echo: cached`, with the usage of every answer |
| `!act` | an `assistant` line with a `tool_use` block, and no `result` until it is killed |
| `!cut` | `stop_reason: max_tokens` |
| `!refuse` | `stop_reason: refusal` |
| `!silent` | an empty `result` |
| `!limit` | an `assistant` line with `error: rate_limit`, a `result` with `is_error: true`, the status 1 |
| `!fail` | a `result` with `is_error: true` and the text `the double failed the call`, the status 1 |
| `!exit` | the status 1 and no `result` |

The conformance suite builds the double and gains the entry `claude` in its table; its sign-in enters `code`.

### D-5 The installer and the documents

The installer needs no change: the adapter's `Setup` drives it. Its test doubles of `curl` and of the shell learn the
address of the CLI's installer. `docs/architecture.md` `A-11` names the Claude Code CLI as the way Claude is driven.
`docs/capabilities.md`: `engine-claude` in progress, then done. `AGENTS.md`: rows for `internal/engine/claude` and
`test/doubles/claude`. `README.md`: the three engines. `.golangci.yml`: the depguard rule of the new adapter.

## Risks / Trade-offs

- [`claude auth login` in a container without a browser is not recorded] → it is first met in the owner's acceptance
  of a switch; a difference found there is a defect of this change.
- [The shapes of a usage limit, a refusal, a cut-off answer and a thinking block come from the documentation and the
  archived adapter, not from a recording] → same.
- [The names `DISABLE_COMPACT` and `DISABLE_UPDATES` are the documentation's] → the context limit of Duq is far below
  the model's window, so the CLI's compaction would not start anyway.
- [The vendor may change the wire format with a CLI update] → the recording names the version; the conformance suite
  pins the shapes the adapter reads.
- [About a second of process start per step] → accepted; see D-2.

## Migration Plan

The pipeline deploys the commit; nothing in the production `.env` changes. Rollback: revert the commit.
