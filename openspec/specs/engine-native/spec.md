# engine-native Specification

## Purpose

Duq's own engine: the adapter `native` calls a model by the chat completion protocol of a provider, with the API key
as its sign-in.

## Requirements

### Requirement: The engine's limits come from the configuration
The core SHALL read `DUQ_ENGINE_TIMEOUT`, a number of seconds above zero, and SHALL refuse to start without it. For
an engine that calls a provider it SHALL refuse to start unless `DUQ_ENGINE_URL` is an absolute `http` or `https`
address.

#### Scenario: Core refuses an engine time limit of zero
- **WHEN** the core is started with `DUQ_ENGINE_TIMEOUT` set to `0`
- **THEN** it exits with a non-zero code and its error names `DUQ_ENGINE_TIMEOUT`

#### Scenario: Core refuses the native engine without an address
- **WHEN** the core is started with the engine `native` and an empty `DUQ_ENGINE_URL`
- **THEN** it exits with a non-zero code and its error names `DUQ_ENGINE_URL`

### Requirement: The key is the sign-in of the native engine

`duq login` with the engine `native` SHALL ask `API key of the model provider` in Duq's field, SHALL check the key with
`GET <URL>/models`, and SHALL keep an accepted key in the database. A refused key SHALL be refused with
`the provider refused this key` under the field, which stays for the next key, keeping nothing. The kept key SHALL be
the engine's kept sign-in; whether the provider accepts it SHALL be asked by `duq login --accepted` alone.

#### Scenario: Login keeps an accepted key
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq login` runs and K is entered
- **THEN** it exits with 0, and `duq login --status` exits with 0
- **AND** the table `secrets` holds the row `engine/native`, and the engine's directory holds no file

#### Scenario: Refused key is asked again
- **GIVEN** the engine `native` without a key, and a key K the provider accepts
- **WHEN** `duq login` runs and a key the provider refuses is entered, then K in its place
- **THEN** it has shown `the provider refused this key` once, under the field, and exits with 0

#### Scenario: Engine with a revoked key is signed out
- **GIVEN** the engine `native` with a kept key that the provider no longer accepts
- **WHEN** `duq login --accepted` runs, then `duq login --status`
- **THEN** the first exits with 3 and the second with 0
- **AND** the install command on a terminal asks `API key of the model provider`

#### Scenario: Pipeline: A kept key the provider refuses is kept and not accepted
- **GIVEN** a kept key and a provider that answers 401
- **WHEN** `duq login --accepted` and `duq login --status` run
- **THEN** the first exits with 3 and the second with 0

### Requirement: The native engine names the provider's refusals
A response of the provider with a status other than 200 SHALL fail the step. The status 401 SHALL be the signed-out
error; the status 402 SHALL be `the model provider's balance is used up.`; any other SHALL be
`the model provider answered <status>: <message>`, with the message of the provider's error, or, when the body holds
none, the text of the status, and nothing more.

#### Scenario: Used-up balance is named
- **GIVEN** a running core with the engine `native` whose provider answers 402
- **WHEN** the owner sends a message
- **THEN** the answer is `Turn failed: the model provider's balance is used up.`

#### Scenario: Provider error is shown with its message
- **GIVEN** a running core with the engine `native` whose provider answers with a status S other than 200, 401 and
  402 and an error with the message M
- **WHEN** the owner sends a message
- **THEN** the answer is `Turn failed: the model provider answered S: M`

#### Scenario: Pipeline: A provider's error without a message is told by its status
- **GIVEN** the `native` engine with a transport that answers 502 with the body `<html>Bad Gateway</html>`
- **WHEN** a step runs
- **THEN** its error is `the model provider answered 502: Bad Gateway`, on one line

### Requirement: The key question shows its input and asks again after an empty answer
The question `API key of the model provider` SHALL show what is typed or pasted. On a terminal a bracketed paste SHALL
yield the pasted text without its markers. An empty answer SHALL be asked again, with `The answer is empty.`, without
asking the provider.

#### Scenario: Pasted key is shown and accepted
- **GIVEN** the install command with the engine `native` at `API key of the model provider` on a terminal, and a key K
  the provider accepts
- **WHEN** the owner pastes K and presses Enter
- **THEN** the terminal shows K in the field, and the command goes on to `Starting Duq`

#### Scenario: Empty key is asked again
- **GIVEN** the install command with the engine `native` at `API key of the model provider`
- **WHEN** the owner presses Enter with nothing typed
- **THEN** the field stays with `The answer is empty.` under it

### Requirement: Ctrl-C at the key question interrupts the sign-in
On a terminal, Ctrl-C at the question `API key of the model provider` SHALL end `duq login` with the single line
`duq: interrupted` on standard error, on a line of its own, and the exit status 130, with the terminal restored and no
key kept. The install command SHALL then end as an interruption.

#### Scenario: Ctrl-C at the key question ends the sign-in
- **GIVEN** `duq login` with the engine `native` without a key, at `API key of the model provider` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** it exits with 130, standard error is `duq: interrupted`, shown on a line of its own, the terminal echoes and
  edits lines again, and `duq login --status` exits with 3

#### Scenario: Ctrl-C at the key question ends the installer
- **GIVEN** the install command with the engine `native` at `API key of the model provider` on a terminal
- **WHEN** the owner presses Ctrl-C
- **THEN** the command prints `duq: interrupted` once, on a line of its own, ends with the status 130, and the shell
  prompt returns

#### Scenario: Pipeline: Ctrl-C at the key question ends its line
- **GIVEN** the field of a sign-in's question on a terminal, with `sk-` typed
- **WHEN** Ctrl-C is pressed
- **THEN** the sign-in returns the interruption, and what is written next starts on a row of its own

### Requirement: engine-native is built of these packages
The capability SHALL be built of `internal/engine` (the port of a model call), `internal/engine/adapter` (what an
engine adapter declares), `internal/engine/registry` (the adapters by name), `internal/engine/step` (what every
adapter shares of a step), `internal/engine/native` (a model provider's adapter), `internal/credentials/store` (the
key in the store of secrets) and `internal/engine/enginetest` (the port's doubles and its contract), each with one
strict depguard rule in `.golangci.yaml`.

#### Scenario: Pipeline: The linter holds the import rules of engine-native
- **WHEN** the pipeline runs `golangci-lint run`
- **THEN** it passes, and an import added to one of these packages that its rule does not allow fails it

### Requirement: The package internal/engine is the port of a model call
`internal/engine` SHALL hold only `Request`, `Reply`, `Engine`, `Message` and the named errors. It SHALL import the
standard library without `net`, `net/http`, `os`, `os/exec`, `database/sql` and `syscall`, and `internal/dialog` and
`internal/tools`, and nothing else. Any package MAY import it.

#### Scenario: Pipeline: The engine port names no driver
- **WHEN** a file of `internal/engine` imports `net/http` or `os`
- **THEN** the linter fails the pipeline

### Requirement: The package internal/engine/adapter declares an engine adapter
`internal/engine/adapter` SHALL hold `Adapter`, `Config`, `Place`, `Provider`, `Setup`, `Credentials`, `Dialogue`,
`Terminal` and `RefusalError`, values and interfaces only. It SHALL import the standard library and `internal/engine`.
Only the engine adapters, `internal/engine/registry`, `internal/engine/process`, `internal/engine/enginetest`,
`internal/credentials/*`, `internal/install`, `internal/provision` and `cmd/duq` SHALL import it.

#### Scenario: Pipeline: The application does not import the adapters' declaration
- **WHEN** a file of `internal/agent` imports `internal/engine/adapter`
- **THEN** the linter fails the pipeline

### Requirement: The package internal/engine/registry lists the adapters
`internal/engine/registry` SHALL hold the one map of the engine adapters by name, with `Get`, the adapter of a name,
`Names`, the names sorted, and `Adapters`, the map. It SHALL be the
only importer of `internal/engine/native`, `internal/engine/claude` and `internal/engine/antigravity`, and only
`cmd/duq`, `internal/install` and `internal/provision` SHALL import it.

#### Scenario: Pipeline: An engine adapter is imported by the registry only
- **WHEN** a file outside `internal/engine/registry` imports `internal/engine/native`
- **THEN** the linter fails the pipeline

#### Scenario: Pipeline: An unknown engine is refused by name
- **WHEN** the core is started with `DUQ_ENGINE=nothing`
- **THEN** it exits with a non-zero code and
  `duq: DUQ_ENGINE: unknown engine "nothing": one of antigravity, claude, native`

### Requirement: The package internal/engine/native is the adapter of a model provider
`internal/engine/native` SHALL hold the adapter `native`: one streamed chat completion per round of a step, its
own client of the provider's chat completion protocol, the conversion of a conversation into the protocol's messages,
and the key as its sign-in. It SHALL import the standard library, `internal/engine`, `internal/engine/adapter`,
`internal/engine/step`, `internal/dialog` and `internal/tools`, and nothing else. It SHALL start no program and
read no file and no variable.

#### Scenario: Pipeline: The native adapter imports no library of a provider
- **WHEN** a file of `internal/engine/native` imports a module outside the standard library and the packages its rule
  names
- **THEN** the linter fails the pipeline

### Requirement: The package internal/credentials/store keeps the key in the store of secrets
`internal/credentials/store` SHALL offer the row `secrets.Engine(adapter)` of the store of secrets as the port
`adapter.Credentials`. It SHALL import the standard
library, `internal/engine/adapter` and `internal/secrets`; only `cmd/duq` SHALL import it.

#### Scenario: Pipeline: The key is kept under the engine's name and nothing else is touched
- **GIVEN** a store of secrets in memory that holds the row `channel/telegram`
- **WHEN** a key is saved for `native`, loaded, removed and loaded again
- **THEN** the store held the row `engine/native` with the key, the second load reports that nothing is kept, and
  the row `channel/telegram` is as it was

### Requirement: The package internal/engine/enginetest holds the port's doubles
`internal/engine/enginetest` SHALL hold the recording engine with a step function, the engine in memory that plays
a script of the model by the port's contract, the suite `Contract`, the suite `CredentialsContract`, and the
in-memory `Credentials` and `Dialogue`. Only tests SHALL import it, and no test file SHALL declare another double of
`engine.Engine`, `adapter.Credentials` or `adapter.Dialogue`.

#### Scenario: Pipeline: The engine's doubles are imported by tests only
- **WHEN** a file that is not a test imports `internal/engine/enginetest`
- **THEN** the linter fails the pipeline

### Requirement: The port engine.Engine
`engine.Engine` SHALL offer `Step(ctx, req) (Reply, error)` and `Close() error`; the caller never runs two steps at once and none after `Close`. The port names `ErrSignedOut`, `ErrNoText`, `ErrCutOff`, `ErrRefused`, `ErrTimeout`, `ErrNoUsage`, `ErrUnreachable`, and `ErrMediaUnsupported` (`errors.Is`). When `native` sends image/media parts and the provider answers HTTP `400`, `415`, or `422`, the returned error SHALL match `errors.Is(err, ErrMediaUnsupported)` while keeping its refusal text.

#### Scenario: Pipeline: A step that outlasts its time limit is the timeout
- **GIVEN** an adapter with a time limit of one second on the fake clock, whose provider never answers
- **WHEN** a step runs and the second passes
- **THEN** it returns an error that is `engine.ErrTimeout` to `errors.Is`

#### Scenario: Pipeline: Native engine marks HTTP 400 or 422 media rejections as ErrMediaUnsupported
- **GIVEN** the `native` engine sending image or PDF content parts to a provider that answers HTTP `400`, `415`, or `422` (and a control text-only `400` request plus a media `500` request)
- **WHEN** `Step` runs for each case
- **THEN** media `400`/`415`/`422` errors match `errors.Is(err, engine.ErrMediaUnsupported)` while keeping `"the model provider answered <status>: <message>"`, whereas text-only `400` and media `500` errors do not match `engine.ErrMediaUnsupported`

### Requirement: The request and the reply of a step
`engine.Request` SHALL carry the system text, the summary, the messages, the session, the watcher of the model's message
so far, the tools, and `Joining`, the messages that arrive while the step runs; `engine.Reply` the model's message, the
usage of the step's last model call, the session, and `Joined`, how many messages of `Joining`, from the first on, the
model read. `engine.Message` SHALL be the one builder of the model's message: reasoning, tool parts in order, text.

#### Scenario: Pipeline: The one builder of the model's message orders its parts
- **WHEN** `engine.Message` is given a reasoning, two tool parts and a text
- **THEN** the message has the role assistant and the parts reasoning, call, response, text, in this order

### Requirement: The one builder of a tool call and its response
`dialog.ToolCalled` SHALL be the one builder of a tool call followed by its response, used by `native` and `mcpbridge` alike.

#### Scenario: Pipeline: A tool call is followed by its response
- **WHEN** `dialog.ToolCalled` is given a call's identifier, name, arguments and an error's text
- **THEN** it returns the call part and then the response part of the same identifier and name, marked as an error

### Requirement: The port adapter.Credentials
`adapter.Credentials` SHALL offer `Load`, which returns the kept secret and whether there is one, `Save`, which keeps
a secret in place of the kept one, and `Remove`, after which nothing is kept; a removal of nothing is no error. It names no error
of its own.

#### Scenario: Pipeline: A step without a kept key is signed out
- **GIVEN** the native engine with credentials that keep nothing
- **WHEN** a step runs
- **THEN** it returns `engine.ErrSignedOut`, and the provider is asked nothing

### Requirement: The declaration of an engine adapter
`adapter.Adapter` SHALL declare an adapter's constructor `New`, its sign-in `Login` and the check `SignedIn`,
whether its sign-in is kept (`Credentials`), whether it starts a runtime (`Runtime`), and its `Setup`. `Config` SHALL
give every adapter its model, time limit, log and credentials, an adapter with a runtime its `Place` (the command,
the directory and the `PATH`), and an adapter without one its `Provider` (the URL and the transport).

#### Scenario: Pipeline: The native adapter is given no place of a runtime
- **WHEN** the configuration of the engine `native` is read from an environment with neither `DUQ_ENGINE_COMMAND`
  nor `DUQ_ENGINE_DIR`
- **THEN** it is read without an error

### Requirement: What engine-native stores
The capability SHALL store one secret and nothing else: the provider's key, as the row `engine/native` of the table
`secrets` (its DDL below, sealed as `secrets` states). It SHALL create no table and write no file; a step's reply is
stored by the journal, not by the engine.

```sql
CREATE TABLE secrets (
    name   text  PRIMARY KEY,
    sealed bytea NOT NULL
);
```

#### Scenario: The key is all the native engine stores
- **GIVEN** the production installation signed in on the engine `native`
- **WHEN** the names of the table `secrets` that begin with `engine/` are read, and the volume `engine-data` is listed
- **THEN** the one name is `engine/native`, and the volume holds no file `credential`

### Requirement: The configuration of engine-native
The core SHALL read `DUQ_ENGINE` (string; refused when empty or when it names no registered adapter),
`DUQ_ENGINE_URL` (string; for `native` refused unless an absolute `http` or `https` address) and
`DUQ_ENGINE_TIMEOUT` (whole seconds; refused unless above zero). The model is no variable: `models.json` names it.
None has a default in code.

#### Scenario: Pipeline: The core refuses to start without an engine
- **WHEN** the core is started with an empty `DUQ_ENGINE`
- **THEN** it exits with a non-zero code and its error names `DUQ_ENGINE`

### Requirement: The libraries of engine-native

The adapter SHALL call the provider by `net/http` with no retry and SHALL write by hand the protocol's types (including `reasoning_content` and `reasoning` deltas and optional `reasoning_effort`), the reading of the stream up to `data: [DONE]` with tool-call delta merging, `do`, and message conversion, using no third-party protocol library.

#### Scenario: Pipeline: A stream that ends before it is done fails the step
- **GIVEN** a transport whose stream carries a content chunk and ends without `data: [DONE]`
- **WHEN** a step runs
- **THEN** it returns the error `the model provider's stream ended early.`

#### Scenario: Pipeline: The model's thinking reaches the watcher
- **GIVEN** a transport whose stream carries `reasoning_content` or `reasoning` chunks and then content chunks, and an engine with optional `ReasoningEffort`
- **WHEN** a step runs with a watcher
- **THEN** the watcher receives messages with the reasoning so far and then the text so far, the reply holds both, and `reasoning_effort` is sent only when configured

### Requirement: The native engine tells the model that a tool's response is an error

The `native` adapter SHALL build the provider's message of a tool's response in one function, for the call that
follows the tool and for the history replayed in a later turn alike: the role `tool`, the identifier of the call and
the content. The content of a response that is an error SHALL be the line `[tool error]`, a line break and the
content of the response; the content of any other response SHALL be the content of the response alone.

#### Scenario: Pipeline: A tool's error is marked in the call that follows the tool

- **GIVEN** the `native` engine whose model calls `read_note`, and a tool `read_note` whose result is the error
  `no such note`
- **WHEN** a step runs
- **THEN** the second request ends with the tool message whose content is `[tool error]`, a line break and
  `no such note`

#### Scenario: Pipeline: A tool's error is marked the same way in the replayed history

- **GIVEN** a request whose history holds a tool response `missing` that is an error and a tool response `alpha`
  that is none
- **WHEN** a step of the `native` engine runs
- **THEN** the request carries the tool message `[tool error]`, a line break and `missing`, and the tool message
  `alpha`

#### Scenario: Pipeline: Arguments that are not JSON are answered as an error

- **GIVEN** the `native` engine whose model calls `read_note` with the arguments `{"path":`
- **WHEN** a step runs
- **THEN** the second request carries the tool message `[tool error]`, a line break and
  `invalid arguments for tool "read_note": not JSON`

### Requirement: The engine adapter of a name is looked up by one function

The adapter of a name SHALL be looked up by one function, `Named` of `internal/engine/adapter`, which `Get` of the
registry calls with the registry's map and the installer with the engines it is given. It SHALL refuse an unknown
name with `unknown engine "<name>": one of <the names, sorted>`.

#### Scenario: Pipeline: The lookup of an unknown engine names the engines there are

- **GIVEN** the adapters named `provider` and `vendor`
- **WHEN** the adapter named `gpt` is looked up among them
- **THEN** the error is `unknown engine "gpt": one of provider, vendor`

### Requirement: A tool call of the provider's stream is named by an index the message holds or the next

A piece of a tool call in the provider's stream SHALL name, by its `index`, a call the message already holds, to
which it is added, or the next free one, which begins a call. Any other index SHALL fail the step with
`the model provider sent tool call index <index> after <calls> calls`, and nothing SHALL be allocated for it.

#### Scenario: Two tools of one answer run on the native engine

- **GIVEN** the production installation with the engine `native`
- **WHEN** the owner sends one message that needs two tools of Duq in one answer of the model
- **THEN** both tools are run, and the answer arrives

#### Scenario: Pipeline: A tool call index past the next free one fails the step

- **GIVEN** the `native` engine whose provider streams one chunk with a tool call of the index 2 and no call before
- **WHEN** a step runs
- **THEN** its error is `the model provider sent tool call index 2 after 0 calls`, and no tool is called

#### Scenario: Pipeline: A negative tool call index fails the step

- **GIVEN** the `native` engine whose provider streams a tool call of the index -1
- **WHEN** a step runs
- **THEN** its error is `the model provider sent tool call index -1 after 0 calls`, and no tool is called

#### Scenario: Pipeline: The pieces of two tool calls that interleave make two calls

- **GIVEN** the `native` engine whose provider streams the calls of the indexes 0 and 1 in one chunk, and then a
  piece of the arguments of the index 0
- **WHEN** a step runs
- **THEN** the two tools are called in the order of their indexes, the first with its arguments whole

### Requirement: The native engine calls a model by its provider's API
The `native` adapter SHALL call `POST <URL>/chat/completions` with the bearer key, the model, the system text, the
summary, the messages and the function definitions of `Request.Tools`. On `tool_calls` it SHALL run the calls in
order, append the exchange and call again, until `stop`. The reply SHALL hold the tool parts of the step, the text
of the last completion and the usage of the last completion.

#### Scenario: Core answers through the native engine
- **GIVEN** a running core with the engine `native`, signed in with a key the provider accepts
- **WHEN** the owner sends `hello`
- **THEN** the owner receives the model's answer
- **AND** the data of `model.replied` holds the token counts the provider reported and an empty session

#### Scenario: Native engine names the model of the configuration
- **GIVEN** a running core with the engine `native`
- **WHEN** the owner sends a message
- **THEN** the request to the provider names the model `models.json` names for the level `default` of `native`

### Requirement: The native engine leaves an answer without text to the application
The `native` adapter SHALL return an answer that ended with `stop` as its reply, also when it holds no text: whether
that fails the turn is the application's rule (`engine-isolation`). A stream that reaches `data: [DONE]` and names
no finish reason SHALL fail the step with `the model provider's stream ended early.`

#### Scenario: Pipeline: A native answer of stop without text is a reply
- **GIVEN** the `native` engine with a transport whose stream ends with the finish reason `stop`, no content, a usage
  and `[DONE]`
- **WHEN** a step runs
- **THEN** it returns a reply without a text part and with that usage, and no error

#### Scenario: Pipeline: A native stream without a finish reason ended early
- **GIVEN** the `native` engine with a transport whose stream holds a usage and `[DONE]` and no choice
- **WHEN** a step runs
- **THEN** it fails with `the model provider's stream ended early.`

### Requirement: The reply's text is what the model wrote after its last tool call
The text part of a reply SHALL be the text of the step's last model call. Text the model wrote before a tool call
SHALL be in no part of the reply, and a report to `Request.Watch` after that call SHALL NOT hold it
(`live-answer`). An answer the model ended and then went on after, because a message of `Joining` came, is complete and
SHALL be kept: the text is then the answers in their order, one empty line between them. Every engine SHALL keep this the
same way.

#### Scenario: Pipeline: Text written before a tool call is not in the reply
- **GIVEN** an engine whose model writes `Let me look.`, calls the offered tool `read_note`, and then writes `Done.`
- **WHEN** a step runs with a watcher
- **THEN** the reply's parts are the call, its response and the text `Done.`, and the last report holds the text
  `Done.`

#### Scenario: An answer after a tool holds only the answer
- **GIVEN** the production installation on each engine in turn, with a connected server
- **WHEN** the owner asks Duq to list the connected servers and say `ready` after the list
- **THEN** the final message the owner receives is the text of that turn's `model.replied`, and it holds nothing
  the draft showed before the tool ran

#### Scenario: Pipeline: An answer that a message continues is kept
- **GIVEN** an engine whose model writes the answer `A`
- **WHEN** a message arrives while it writes, and the model then writes `B`
- **THEN** the text of the reply is `A`, an empty line and `B`, `Joined` is 1, the usage is of the last model call, and
  the step after it gets its own answer

### Requirement: The usage of a step is that of its last model call
`Reply.Usage` SHALL be the token counts of the last model call of the step, its input tokens holding its cache reads
and writes, so that the input and output tokens together are the size of the context after the step. A step with
several model calls SHALL NOT add their counts.

#### Scenario: Pipeline: A step with two model calls reports the second call's usage
- **GIVEN** an engine whose model calls the offered tool `read_note` in a call of the usage `(100, 20, cached 50)`
  and answers `Done.` in a call of the usage `(140, 10, cached 100)`
- **WHEN** a step runs
- **THEN** the reply's usage is `(140, 10, cached 100)`

#### Scenario: The context's size after a turn with a tool is the size of its last call
- **GIVEN** the production installation on each engine in turn, with a connected server
- **WHEN** the owner asks Duq to list the connected servers, and then sends `hello`
- **THEN** the `input_tokens` of the first turn's `model.replied` are below the `input_tokens` of the second turn's

### Requirement: A step whose runtime reports no usage fails
A step whose runtime or provider reported no token counts for its last model call SHALL fail with an error whose
text begins with `the engine reported no usage.`; an adapter whose runtime said why SHALL add the runtime's words
after it. No adapter SHALL return a reply without usage or name this failure otherwise.

#### Scenario: Pipeline: An answer without usage fails the step on every engine
- **GIVEN** an engine whose model answers `pong` and whose runtime reports no usage
- **WHEN** a step runs
- **THEN** it fails with an error whose text begins with `the engine reported no usage.`

### Requirement: A tool the request does not offer is refused to the model
When the model calls a tool `Request.Tools` does not list, or any tool when `Request.Tools` is nil, no tool SHALL
run and the step SHALL NOT fail by it: the model SHALL be answered that the tool is unknown or not allowed, and the
step SHALL go on to the model's next answer. The reply SHALL hold no tool part of that call.

#### Scenario: Pipeline: A call of a tool that was not offered does not fail the step
- **GIVEN** an engine whose model calls `delete_note` and then answers `I cannot.`, and a request that offers
  `read_note` alone
- **WHEN** a step runs
- **THEN** `read_note` is not called, and the step returns a reply whose only part is the text `I cannot.`

#### Scenario: Pipeline: The native engine tells the model the tool is unknown
- **GIVEN** the `native` engine with a transport whose first stream calls `delete_note` and whose second answers
  `I cannot.`, and a request that offers no tool
- **WHEN** a step runs
- **THEN** the second request carries the tool message `[tool error]`, a line break and `unknown tool "delete_note"`,
  and the step returns the reply `I cannot.`

### Requirement: One suite holds the contract of every engine
`enginetest.Contract` SHALL be the one suite of the contract of `engine.Engine`: an answer, a tool call with its
parts in order, text around a tool call, the usage of several model calls, a tool that was not offered, an answer
without usage, an error of `Request.Tools.Call`, which fails the step, and the messages of `Joining`. The adapters `native`, `claude` and
`antigravity`, `remote.Client` and the engine in memory SHALL each run it, given a script of what the model does.

#### Scenario: Pipeline: Every implementation of the engine port passes the one suite
- **WHEN** the unit tests run
- **THEN** `enginetest.Contract` runs in the tests of `internal/engine/native`, `internal/engine/claude`,
  `internal/engine/antigravity`, `internal/engine/remote` and `internal/engine/enginetest`, and every case passes
  in each

### Requirement: The package internal/engine/step is what every adapter shares of a step
`internal/engine/step` SHALL hold `Timed`, the bound of a step, and `Written`, what the model has written so far in
a step: its reasoning, the text of its current model call, dropped at a tool call, and the report of both to the
watcher. It SHALL import the standard library, `internal/engine` and `internal/dialog`. Only `internal/engine/native`,
`claude`, `antigravity` and `process` SHALL import it.

#### Scenario: Pipeline: The text so far is dropped at a tool call
- **GIVEN** a `step.Written` with a watcher that was given the reasoning `Think` and the text `Let me look.`
- **WHEN** it is told of a tool call and then given the text `Done.`
- **THEN** the watcher's last message holds the reasoning `Think` and the text `Done.`, as the message it returns

#### Scenario: Pipeline: What every adapter shares of a step is imported by the adapters only
- **WHEN** a file outside `internal/engine/native`, `claude`, `antigravity` and `process` imports
  `internal/engine/step`
- **THEN** the linter fails the pipeline

### Requirement: A step takes the messages that arrive while it runs
An engine SHALL give the model a message of `Joining` at the next model call that can hold it, SHALL NOT wait for one, and
SHALL NOT count one it received and the model did not read. The engine `native` SHALL receive them before each completion
after the first, and when a completion ends with `stop`, where a message there is makes it ask for another completion.

#### Scenario: Pipeline: A message that comes while a tool runs is read by the next model call
- **WHEN** a message arrives on `Joining` while a tool of the step runs
- **THEN** the next model call holds the tool's result and then the message, the reply holds one text, and `Joined` is 1

#### Scenario: Pipeline: Two messages in one step are both read
- **WHEN** a message arrives while a tool of the step runs, and another while the next one does
- **THEN** the model reads both in their order, and `Joined` is 2

#### Scenario: Pipeline: A step without a message does not wait for one
- **GIVEN** a request whose `Joining` stays open and gives nothing
- **WHEN** a step runs
- **THEN** it ends as without `Joining`, and `Joined` is 0

#### Scenario: Pipeline: A step that fails after it took a message leaves a working engine
- **WHEN** a step fails after the model read a message
- **THEN** it returns the error, and the next step is answered

#### Scenario: Pipeline: A step whose caller stops it while a message arrives leaves nothing running
- **WHEN** the context of a step ends while a message is passed on
- **THEN** the step returns the context's error, and no goroutine of it is left

### Requirement: The tool calls of a step run concurrently and record their parts in call order
`engine.Request.Tools` MAY be called concurrently by multiple tool calls of one step, each carrying its call index via `tools.WithCallIndex`. `Reply.Message` SHALL hold their tool-call and tool-response parts in call order, `approval.Pending` requests SHALL be recorded in that same call order without races, and `enginetest.Contract` SHALL require sibling tool calls of a round to run concurrently.

#### Scenario: Pipeline: A step's tool calls run concurrently and keep call order
- **GIVEN** a step whose first model call calls `read_note` twice, and a provider whose call requires both calls to be in flight concurrently before either returns
- **WHEN** the step runs on each implementation of the engine port, and when call 0 finishes after call 1
- **THEN** both calls run concurrently without error, `Reply.Message` holds each call followed by its response in the order the calls were made, and concurrent gated calls record `approval.Pending` items ordered by call index

#### Scenario: Concurrent tool calls of one answer run in parallel
- **GIVEN** the production installation with two tools that the model calls together in one round
- **WHEN** the owner asks a question that triggers both tool calls in one model round
- **THEN** both tools execute concurrently during the round, their parts are recorded in `model.replied` in call order, and the owner receives the final answer

### Requirement: Shared protocol module for native engine

`internal/engine/native` SHALL delegate OpenAI-compatible Chat Completions SSE stream parsing, tool-call delta merging, wire structs, and HTTP status classification to `github.com/duq-ecosystem/engine/native`, keeping only Duq's dialog/tools mapping and step policy in `duq`.

#### Scenario: Pipeline: native engine tests pass using shared github.com/duq-ecosystem/engine/native

- **WHEN** `go test ./internal/engine/native/...` runs
- **THEN** all streaming, usage, media-rejection, and contract tests pass without a local `stream.go` SSE parser
