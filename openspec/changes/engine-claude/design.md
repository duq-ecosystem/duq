## Context

There is no Go Agent SDK. The official Python and TypeScript SDKs start the Claude Code CLI as a child process and
speak its stream-json protocol. The archived project's Claude adapter (read line by line) did so through the Python
SDK: one warm process per conversation, the subscription token of `claude setup-token` in `CLAUDE_CODE_OAUTH_TOKEN`,
the CLI's compaction and memory turned off, API keys kept out of the CLI's environment. Its table of models by level
lived in one file. This change does the same in Go.

Facts from five real runs of `claude` 2.1.335 (four of them recorded in `test/doubles/claude/testdata`) and from the
vendor's documentation (read on 2026-12-16):

- A process started with `-p --input-format stream-json --output-format stream-json --verbose` reads one JSON line
  per user message and, for each, writes `system` (`subtype: init`), `assistant` lines (one content block per line:
  `text`, `thinking` or `tool_use`), sometimes `rate_limit_event`, and one `result`; then it waits for the next line
  and exits with 0 when its input is closed. The first answer took 6 seconds, the next 0.8.
- `result` carries `subtype`, `is_error`, `result` (the text), `stop_reason` (`end_turn`, `max_tokens`, `refusal`),
  `session_id` and `usage` (`input_tokens`, `cache_creation_input_tokens`, `cache_read_input_tokens`,
  `output_tokens`).
- `--session-id <uuid>` names a new session, `--resume <uuid>` continues one in a new process. A session the CLI does
  not have ends the process with the status 1 and a `result` whose `startup_failure_reason` is
  `resume_target_not_found`.
- Without credentials the CLI writes an `assistant` line with `error: "authentication_failed"` and a `result` with
  `is_error: true`. `claude auth status` reports a token of the environment as signed in without checking it.
  `claude setup-token` needs a terminal and prints the token; it stores nothing.
- `--tools ""`, `--system-prompt`, `--setting-sources ""`, `--strict-mcp-config` and `--disable-slash-commands` leave
  no tool, the caller's system text, and no settings, MCP servers or skills.
- The executable needs glibc only; the core's image has it.
- The runtime of the production server lists `gemini-4-neon-high`, `gemini-4-hydrogen-low` and
  `gemini-4-carbon-high` among its models.

## Goals / Non-Goals

**Goals:** a third adapter behind the unchanged `Engine` interface; one place for the names of models.

**Non-Goals:** tools, streaming, a level other than `default` in a call, switching production.

## Decisions

### D-1 The table of models

`models.json` in the repository root, embedded by the root package as `duq.Models`:

```json
{
  "default": {"antigravity": "gemini-4-neon-high", "claude": "claude-sonnet-5-5", "native": "deepseek-flash"},
  "cheap": {"antigravity": "gemini-4-hydrogen-low", "claude": "claude-haiku-5-5", "native": "deepseek-flash"},
  "strong": {"antigravity": "gemini-4-carbon-high", "claude": "claude-opus-5-5", "native": "deepseek-v4-pro"}
}
```

The values are those of the archived table, with the effort of Antigravity inside its identifier. The package
`internal/models` has `Parse(data []byte) (Table, error)`, the levels `Default`, `Cheap`, `Strong`, and
`Table.Model(level, engine string) (string, error)`; `Parse` refuses unknown fields. No model identifier is written
anywhere else: not in an adapter, a double, a test or `.env.example`.

`cmd/duq` sets `engine.Config.Model` to the model of the level `Default` of `DUQ_ENGINE`. Removed:
`DUQ_ENGINE_MODEL` from the core's configuration, `compose.yaml`, `.env.example` and the installer; `Setup.Model`
from the port. The scenario "Table names a model of every level for every adapter" is a test of `internal/models`
against `registry.Names()`. The doubles of every engine answer `!model` with the model they were given.

### D-2 The adapter `internal/engine/claude`

`Adapter()` returns `Setup{Install: "curl -fsSL https://claude.ai/install.sh | bash", Executable:
".local/bin/claude"}`. It uses `os/exec` and `encoding/json`. Every command of the CLI runs in the working directory
`<Dir>/claude/work` (created empty, mode `0700`) with exactly this environment:

| Variable | Value |
|---|---|
| `HOME` | `<Dir>` |
| `PATH` | the core's |
| `CLAUDE_CONFIG_DIR` | `<Dir>/claude` |
| `CLAUDE_CODE_OAUTH_TOKEN` | the kept token; absent for `setup-token` |
| `DISABLE_AUTO_COMPACT` | `1` (the context is Duq's) |
| `CLAUDE_CODE_DISABLE_AUTO_MEMORY` | `1` |
| `DISABLE_AUTOUPDATER` | `1` (the executable is mounted from the host) |

`Login` runs `<Command> setup-token` on the terminal of the sign-in; when it has exited with 0, it prints
`Paste the token: `, reads one line (without echo on a terminal, `golang.org/x/term`), and saves a non-empty one
with `Credentials.Save` (D-7); an empty line is asked again, and the end of the input is the error
`no token was entered`. `SignedIn` is true when `Credentials.Load` finds a token.

### D-3 The process and a step

The engine keeps one process, as the Antigravity adapter does, started with

```
-p --input-format stream-json --output-format stream-json --verbose --model <Model> --system-prompt <System>
--tools "" --setting-sources "" --strict-mcp-config --disable-slash-commands
```

followed by `--resume <Session>` or `--session-id <new UUID>` (`crypto/rand`, version 4). Its standard error goes to
the log, line by line. `Close` closes its input and waits for it.

A step, under the time limit of the port:

1. No kept token: `engine.ErrSignedOut`. The token is loaded when a process is started.
2. The process is used when it runs, was started with the system text of the request, and its session is the session
   of the request. Otherwise it is stopped and another is started: with `--resume` when the request names a session,
   with a new session when it names none.
3. One line is written to the input:
   `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"…"}, …]},"parent_tool_use_id":null}`,
   the texts being `engine.Prompt` (D-4), whole in a new session.
4. Lines are read until a `result`. A `thinking` block is added to the reasoning; a `tool_use` block ends the step
   with `the model tried to use a tool; tools are not available yet.` and stops the process; the `error` field of an
   `assistant` line is remembered.
5. The `result`, in this order:
   - `startup_failure_reason` is `resume_target_not_found`: the step starts a process with a new session and sends
     the whole context once. This is not a retry: the session is a cache of the context;
   - the remembered error is `authentication_failed`: the token is removed with `Credentials.Remove`, the process stopped, and the error
     is `engine.ErrSignedOut`;
   - the remembered error is `rate_limit`: `the Claude subscription's usage limit is reached.`;
   - `stop_reason` is `max_tokens`: `engine.ErrCutOff`; `refusal`: `engine.ErrRefused`;
   - `is_error` is true: `the Claude CLI failed: <text>`, the text being `result`, or the first of `errors`;
   - `result` is empty: `engine.ErrNoText`.
6. The output ends before a `result`: `the Claude CLI exited without a result.`
7. The time limit ends the step: the process is stopped and the error is `engine.ErrTimeout`.

The reply: a reasoning part when there is reasoning, then a text part with `result`; the usage with the input
`input_tokens + cache_creation_input_tokens + cache_read_input_tokens` and the output `output_tokens`; the session
`session_id`.

### D-4 The prompt of a session, shared

The Antigravity adapter's rule moves to the port as `engine.Prompt(req Request, fresh bool) []string`: one text per
message after the last assistant message, preceded, when `fresh`, by the summary block and the history block. Both
adapters with sessions use it; the Antigravity adapter's own copy is removed.

### D-5 The double `test/doubles/claude`

A program that stands for the CLI. It refuses, with the status 2, any arguments other than `setup-token` and those
of D-3 in their order, and an environment that differs from D-2 in its names.

- `setup-token` adds a line to `$CLAUDE_CONFIG_DIR/double/setup-token` and prints `Your token: t-1`.
- With a token other than `t-1` a message gets the lines of the recorded signed-out run.
- It keeps a session as `$CLAUDE_CONFIG_DIR/double/<session>.json`; `--resume` of one it does not have writes the
  recorded line and exits with 1.
- For every input line it writes an `init` line, `assistant` lines and a `result` in the recorded shapes, with the
  usage 2 input, 90 cache-written, 8 cache-read and 10 output tokens. Its answers are those of the Antigravity double
  for the same messages (`echo: X` with a `thinking` block `thinking: X`; `!history`, `!system`, `!tools`, `!summary`,
  `!usage <n>`, `!model`, the summarising answer, `!unsummarisable`, `!hold <name>` with the FIFO in
  `$CLAUDE_CONFIG_DIR/double`), and:

| Message | Answer |
|---|---|
| `!process` | `echo: ` and its process identifier |
| `!credentials` | `echo: ` and the names, joined by `,`, of `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN` and `CLAUDE_CODE_OAUTH_TOKEN` that are set |
| `!act` | an `assistant` line with a `tool_use` block, and no `result` |
| `!cut` | `stop_reason: max_tokens` |
| `!refuse` | `stop_reason: refusal` |
| `!silent` | an empty `result` |
| `!limit` | an `assistant` line with `error: rate_limit` and a `result` with `is_error: true` |
| `!fail` | a `result` with `is_error: true` and the text `the double failed the call` |
| `!exit` | the status 1 and no `result` |

The conformance suite builds the double and gains the entry `claude` in its table; its sign-in enters `t-1`, and
signed out is no kept token.

### D-6 The installer and the documents

The installer loses the model (D-1) and otherwise needs no change: the adapter's `Setup` drives it. Its test doubles
of `curl` and of the shell learn the address of the CLI's installer. `docs/architecture.md`: `A-11` names the Claude
Code CLI as the way Claude is driven, and a new rule names `models.json` as the one place of model names.
`docs/capabilities.md`: `engine-claude` in progress, then done. `AGENTS.md`: rows for `models.json`,
`internal/models`, `internal/engine/claude` and `test/doubles/claude`. `README.md`: the three engines.
`.golangci.yml`: the depguard rule of the new adapter.

### D-7 The credentials of a sign-in

The port gains

```go
// Credentials keeps what the sign-in of one engine handed to Duq.
type Credentials interface {
	// Load returns the kept secret and whether there is one.
	Load(ctx context.Context) (string, bool, error)
	Save(ctx context.Context, secret string) error
	Remove(ctx context.Context) error
}
```

and `Config.Credentials`. Its adapter `internal/credentials/postgres` is made for one engine name and reads and
writes the table of the migration `0003_credentials.sql`:

```sql
CREATE TABLE credentials (
    engine   text PRIMARY KEY,
    secret   text NOT NULL,
    saved_at timestamptz NOT NULL DEFAULT now()
);
```

`Save` is one `INSERT … ON CONFLICT (engine) DO UPDATE`. The native adapter loads its key with it on every step and
saves it in `Login`; its file `key` and the code that writes it are removed. The Antigravity adapter does not use it.

`duq login` and `duq login --status` read `DUQ_POSTGRES_DSN`, open the database and apply the migrations, as the
core does at its start, when the adapter of `DUQ_ENGINE` uses credentials; `Adapter` gains the field
`Credentials bool` that says so. The installer runs both without `--no-deps`, so that `docker compose run` starts
the database first; nothing else of its order changes. The conformance suite gives every adapter a `Credentials`
kept in memory.

`docs/architecture.md`: `A-10` becomes "All configuration comes from one `.env` file; `.env.example` lists every
variable. A key or a token that a sign-in hands to Duq is kept in the database."

## Risks / Trade-offs

- [`claude setup-token` in the core's container and a token of it in a step are not recorded] → first met in the
  owner's acceptance of a switch; a difference found there is a defect of this change.
- [The shapes of a usage limit, a refusal, a cut-off answer and a thinking block come from the documentation and the
  archived adapter, not from a recording] → same.
- [The owner pastes the token the CLI printed] → `setup-token` needs the terminal for itself, so its output cannot be
  read by the installer.
- [The vendor may change the wire format with a CLI update] → the recording names the version; the conformance suite
  pins the shapes the adapter reads.
- [An installation cannot choose its model] → the table is one file; a choice per installation is a later capability.

## Migration Plan

The pipeline deploys the commit by `install.sh`, which drops `DUQ_ENGINE_MODEL` from the production `.env`; the
production model stays `gemini-4-neon-high`, now from the table. Rollback: revert the commit.
