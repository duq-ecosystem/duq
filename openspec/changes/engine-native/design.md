## Context

The engine port (`internal/engine`) is shaped for an engine without sessions; its only adapter drives a vendor's
runtime as a child process. The provider's documentation (DeepSeek, read on 2026-12-16) gives: the base address
`https://api.deepseek.com`, `POST /chat/completions` and `GET /models` with `Authorization: Bearer <key>`; the models
`deepseek-flash` and `deepseek-v4-pro`, both with a context of 1048576 tokens; thinking on by default; the answer in
`choices[0].message.content` and the reasoning in `choices[0].message.reasoning_content`; the usage in
`usage.prompt_tokens` and `usage.completion_tokens`; the finish reasons `stop`, `length`, `content_filter`,
`tool_calls`, `insufficient_system_resource`, `aborted`; the statuses 400, 401, 402, 422, 429, 500, 503; empty lines
sent while a request waits. The old native engine of the archived project was read line by line: it sent the model
and the messages only, dropped the reasoning of earlier answers, and did not retry.

## Goals / Non-Goals

**Goals:** a second adapter behind the unchanged `Engine` interface; one sign-in mechanism for every engine; the port
contract complete enough that both adapters fail the same way.

**Non-Goals:** tools, streaming, effort, retries, cost, switching production.

## Decisions

### D-1 The port

```go
var (
	ErrNoText  = errors.New("the engine returned no text.")
	ErrCutOff  = errors.New("the model's answer was cut off at its length limit.")
	ErrRefused = errors.New("the model refused to answer.")
	ErrTimeout = errors.New("the model did not answer in time.")
)

type Config struct {
	Model   string
	Command string
	Dir     string
	// URL is the address of the model provider, for an adapter that calls one.
	URL string
	// Timeout is the longest a call may take.
	Timeout time.Duration
	Log     *slog.Logger
}

type Setup struct {
	Model string
	// URL is the address of the model provider the installer writes, or empty.
	URL string
	// Install and Executable are empty for an adapter without a runtime.
	Install, Executable string
}
```

Every adapter runs a step under `context.WithTimeout(ctx, cfg.Timeout)` and returns `ErrTimeout` when that context
ended and the caller's did not. The timer of that context is the one timer of this change.

### D-2 Configuration

`DUQ_ENGINE_TIMEOUT` (seconds, integer above zero; `.env.example`: `600`) and `DUQ_ENGINE_URL` (`.env.example`:
empty) join the configuration of `cmd/duq`, for the core and for `duq login`. An error of a sign-in names
`DUQ_ENGINE_COMMAND` only for an adapter with a runtime. `compose.yaml` passes `DUQ_ENGINE_TIMEOUT: ${DUQ_ENGINE_TIMEOUT:?}` and
`DUQ_ENGINE_URL: ${DUQ_ENGINE_URL-}`. The core refuses to start when the adapter's `Setup.URL` is not empty and
`DUQ_ENGINE_URL` is empty or not an absolute `http` or `https` address. `DUQ_ENGINE_RUNTIME` keeps its mount: for an
adapter without a runtime it is `/dev/null`, and the adapter never runs `Config.Command`.

### D-3 The adapter `internal/engine/native`

`Adapter()` returns `Setup{Model: "deepseek-flash", URL: "https://api.deepseek.com"}`. It uses `net/http` with one
client per engine and `encoding/json`.

A step:

1. The key is read from `<Dir>/key` on every step; a missing file is `engine.ErrSignedOut`.
2. The body is `{"model": <Model>, "messages": [...], "stream": false}` and nothing else. The messages are: one
   `system` message with the system text; then the summary, when there is one, as a `user` message
   `<conversation_summary>\n<summary>\n</conversation_summary>`; then the messages of the request with their text
   only. Neighbouring messages of one role are joined into one, their texts separated by an empty line: a provider
   may refuse two in a row.
3. `POST <URL>/chat/completions` with `Authorization: Bearer <key>` and `Content-Type: application/json`.
4. The status 401 is `engine.ErrSignedOut`; 402 is `the model provider's balance is used up.`; any other status but
   200 is `the model provider answered <status>: <message>`, where the message is `error.message` of the body, or
   the status text when the body has none. A response without a choice is `ErrNoText`.
5. Of `choices[0]`: the finish reason `length` is `ErrCutOff`, `content_filter` is `ErrRefused`, `tool_calls` is
   `the model tried to use a tool; tools are not available yet.`, any other but `stop` is
   `the model call ended early: <reason>.`; an empty `message.content` is `ErrNoText`.
6. The reply: a reasoning part with `message.reasoning_content` when it is not empty, then a text part with
   `message.content`; the usage from `prompt_tokens` and `completion_tokens`; an empty session.

`Login` prints `API key of the model provider: `, reads one line (without echo when the input is a terminal, with
`golang.org/x/term`, already a dependency), calls `GET <URL>/models` with it, and on 200 writes `<Dir>/key` with the
mode `0600` by renaming a temporary file; on 401 it prints `The provider refused this key.` and asks again; any other
status ends it with the error of step 4. Both checks of a key run within the time limit of D-1. `SignedIn` is `GET <URL>/models` with the kept key: 200 is true, 401 or a
missing file is false, anything else an error. `Close` closes the client's idle connections.

Alternative rejected: the key in `.env`. The installer keeps the values of an existing `.env`, so a revoked key would
never be asked again; and the engines would have two sign-in mechanisms.

### D-4 The Antigravity adapter

It gains the time limit of D-1: on `ErrTimeout` it stops the runtime process, so that the next step starts another.
The stop reasons of the protocol map to the errors of D-1: `max_tokens` to `ErrCutOff`, `refusal` to `ErrRefused`;
its own `errNoText` is replaced by `engine.ErrNoText`. Its `Setup` gains no address.

### D-5 The doubles

`test/doubles/chatapi` is a program that serves the two paths of D-3 on `127.0.0.1:0` and prints
`listening http://127.0.0.1:<port>` as its first line. It accepts the keys listed, one per line, in the file named by
`CHATAPI_KEYS`, read on every request, and answers 401 with `{"error":{"message":"Authentication Fails"}}` to any
other. It answers 400 to a request with two neighbouring messages of one role or with a field other than `model`,
`messages` and `stream`. It splits the user messages at empty lines, takes the last part as the message it acts on,
the parts before it as the earlier user messages, and a part that is a summary block as the summary. Its answers are
those of the Antigravity double for the same messages (`echo: X` with the reasoning `thinking: X` and the usage 100
and 10; `!history`, `!system`, `!tools`, `!summary`, `!usage <n>`, the summarising answer, `!hold <name>`, whose FIFO it expects in the directory of the keys file), and:

| Message | Answer |
|---|---|
| `!model` | `echo: ` and the model of the request |
| `!act` | the finish reason `tool_calls` |
| `!cut` | the finish reason `length` |
| `!refuse` | the finish reason `content_filter` |
| `!silent` | the finish reason `stop` and an empty content |
| `!fail` | the status 500 with `{"error":{"message":"the double failed the call"}}` |
| `!balance` | the status 402 |
| `!exit` | the connection is closed without a response |

The Antigravity double gains `!cut` (the stop reason `max_tokens`), `!refuse` (`refusal`) and `!silent` (no text).

The conformance suite builds both doubles; its table of doubles gains `native`: it starts the chat API double, takes
the address from its first line, and signs in through the adapter's `Login` with a key of the double's file; signed
out is an empty file.

### D-6 The installer

- The model, the address and the runtime are found from the adapter of the chosen engine: `DUQ_ENGINE_URL` is
  `Setup.URL`; `DUQ_ENGINE_RUNTIME` is `/dev/null` when `Setup.Install` is empty.
- `DUQ_ENGINE` of the environment is preferred to the one of an existing `.env`. When the two differ, the existing
  values of `DUQ_ENGINE_MODEL`, `DUQ_ENGINE_URL` and `DUQ_ENGINE_RUNTIME` are not used.
- The sign-in step is unchanged: `duq login --status`, then `duq login` on the installer's terminal.

The README names the switch: `curl … | sudo DUQ_ENGINE=native sh`.

### D-7 Documents

`docs/architecture.md`: `A-10` becomes "All configuration comes from one `.env` file; `.env.example` lists every
variable. What an engine's sign-in obtains is kept in the engine's directory." `docs/capabilities.md`:
`engine-native` in progress, then done. `AGENTS.md`: rows for `internal/engine/native` and `test/doubles/chatapi`.
`README.md`: the two engines and the switch.

## Risks / Trade-offs

- [The double is written from the documentation, not from a recorded exchange] → the real provider is first met in
  the owner's acceptance; a difference found there is a defect of this change.
- [Joined user messages lose their boundaries for the model] → only messages of failed turns and the summary are
  joined; the empty line keeps them apart.
- [`/dev/null` as a runtime path] → one static `compose.yaml` cannot drop a mount; the value is written by the
  installer and explained in `.env.example`.
- [An answer longer than the provider's default output limit] → `ErrCutOff` fails the turn; the answer length is a
  later choice.

## Migration Plan

The pipeline deploys the commit by `install.sh`, which adds `DUQ_ENGINE_TIMEOUT=600` and an empty `DUQ_ENGINE_URL`
to the production `.env`; `DUQ_ENGINE` there is unchanged. Rollback: revert the commit.
