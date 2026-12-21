## REMOVED Requirements

### Requirement: Production keeps its engine
**Reason**: It states what one past deployment did ("the deployment of this change"), not what the engine does; no
code and no test of this repository is its subject.
**Migration**: None. That an installation keeps the engine of its `.env` is a requirement of `install`.

## ADDED Requirements

### Requirement: engine-native is built of these packages
The capability SHALL be built of `internal/engine` (the port of a model call), `internal/engine/adapter` (what an
engine adapter declares), `internal/engine/registry` (the adapters by name), `internal/engine/native` (the adapter of
a model provider), `internal/credentials/store` (the key in the store of secrets) and `internal/engine/enginetest`
(the port's doubles), each with one strict depguard rule in `.golangci.yaml` but `enginetest`, which as a package of
tests' doubles has none.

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
`internal/engine/registry` SHALL hold the one map of the engine adapters by name and `Get(name string)
(adapter.Adapter, error)`, `Names() []string`, sorted, and `Adapters() map[string]adapter.Adapter`. It SHALL be the
only importer of `internal/engine/native`, `internal/engine/claude` and `internal/engine/antigravity`, and only
`cmd/duq`, `internal/install` and `internal/provision` SHALL import it.

#### Scenario: Pipeline: An engine adapter is imported by the registry only
- **WHEN** a file outside `internal/engine/registry` imports `internal/engine/native`
- **THEN** the linter fails the pipeline

#### Scenario: Pipeline: An unknown engine is refused by name
- **WHEN** the core is started with `DUQ_ENGINE=nothing`
- **THEN** it exits with a non-zero code and `duq: DUQ_ENGINE: no engine adapter named "nothing"`

### Requirement: The package internal/engine/native is the adapter of a model provider
`internal/engine/native` SHALL hold the adapter `native`: one streamed chat completion per round of a step, its
own client of the provider's chat completion protocol, the conversion of a conversation into the protocol's messages,
and the key as its sign-in. It SHALL import the standard library, `internal/engine`, `internal/engine/adapter`,
`internal/engine/process`, `internal/dialog` and `internal/tools`, and nothing else. It SHALL start no program and
read no file and no variable.

#### Scenario: Pipeline: The native adapter imports no library of a provider
- **WHEN** a file of `internal/engine/native` imports a module outside the standard library and the packages its rule
  names
- **THEN** the linter fails the pipeline

### Requirement: The package internal/credentials/store keeps the key in the store of secrets
`internal/credentials/store` SHALL hold `New(store secrets.Store, adapter string) *Credentials`, the row
`secrets.Engine(adapter)` of the store of secrets as the port `adapter.Credentials`. It SHALL import the standard
library, `internal/engine/adapter` and `internal/secrets`; only `cmd/duq` SHALL import it.

#### Scenario: Pipeline: The key is kept under the engine's name and nothing else is touched
- **GIVEN** a store of secrets in memory that holds the row `channel/telegram`
- **WHEN** a key is saved for `native`, loaded, removed and loaded again
- **THEN** the store held the row `engine/native` with the key, the second load reports that nothing is kept, and
  the row `channel/telegram` is as it was

### Requirement: The package internal/engine/enginetest holds the port's doubles
`internal/engine/enginetest` SHALL hold the recording engine with a step function and the in-memory `Credentials`
and `Dialogue`. Only tests SHALL import it, and no test file SHALL declare another double of `engine.Engine`,
`adapter.Credentials` or `adapter.Dialogue`.

#### Scenario: Pipeline: The engine's doubles are imported by tests only
- **WHEN** a file that is not a test imports `internal/engine/enginetest`
- **THEN** the linter fails the pipeline

### Requirement: The port engine.Engine
`engine.Engine` SHALL be `Step(ctx context.Context, req Request) (Reply, error)` and `Close() error`. The caller
never runs two steps at once. `Step` SHALL end with the reply or an error; the errors it names are `ErrSignedOut`,
`ErrNoText`, `ErrCutOff`, `ErrRefused`, `ErrTimeout`, `ErrNoUsage`, `ErrToolRejected` and `ErrClosed`, and, of a
client that did not reach the engine, `ErrUnreachable`. A step after `Close` of an engine that keeps a runtime SHALL
be `ErrClosed`.

#### Scenario: Pipeline: A step that outlasts its time limit is the timeout
- **GIVEN** an adapter with a time limit of one second on the fake clock, whose provider never answers
- **WHEN** a step runs and the second passes
- **THEN** it returns an error that is `engine.ErrTimeout` to `errors.Is`

### Requirement: The request and the reply of a step
`engine.Request` SHALL hold `System string`, `Summary string`, `Messages []dialog.Message`, `Session string`, `Watch
func(dialog.Message)` and `Tools tools.Provider`; `engine.Reply` SHALL hold `Message dialog.Message`, `Usage
dialog.Usage` and `Session string`. `Message(thought bool, reasoning, text string, toolParts ...dialog.Part)
dialog.Message` SHALL be the one builder of the model's message: reasoning, tool parts, text.

#### Scenario: Pipeline: The one builder of the model's message orders its parts
- **WHEN** `engine.Message` is given a reasoning, two tool parts and a text
- **THEN** the message has the role assistant and the parts reasoning, call, response, text, in this order

### Requirement: The one builder of a tool call and its response
`dialog.ToolCalled(id, name string, arguments json.RawMessage, content string, isError bool) []dialog.Part` SHALL be
the one builder of a tool call followed by its response, used by `native` and `mcpbridge` alike.

#### Scenario: Pipeline: A tool call is followed by its response
- **WHEN** `dialog.ToolCalled` is given a call's identifier, name, arguments and an error's text
- **THEN** it returns the call part and then the response part of the same identifier and name, marked as an error

### Requirement: The port adapter.Credentials
`adapter.Credentials` SHALL be `Load(ctx context.Context) (string, bool, error)`, which returns the kept secret and
whether there is one, `Save(ctx context.Context, secret string) error`, which keeps it in place of the kept one, and
`Remove(ctx context.Context) error`, after which nothing is kept; a removal of nothing is no error. It names no error
of its own.

#### Scenario: Pipeline: A step without a kept key is signed out
- **GIVEN** the native engine with credentials that keep nothing
- **WHEN** a step runs
- **THEN** it returns `engine.ErrSignedOut`, and the provider is asked nothing

### Requirement: The declaration of an engine adapter
`adapter.Adapter` SHALL hold `New func(Config) (engine.Engine, error)`, `Login func(ctx context.Context, cfg Config,
d Dialogue, t Terminal) error`, `SignedIn func(ctx context.Context, cfg Config) (bool, error)`, `Credentials bool`,
`Runtime bool` and `Setup Setup`. `Config` SHALL hold `Model string`, `Timeout time.Duration`, `Log *slog.Logger`,
`Credentials Credentials`, `Place Place` (`Command`, `Dir`, `Path string`) and `Provider Provider` (`URL string`,
`Transport http.RoundTripper`).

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
The adapter SHALL call the provider by `net/http` with no retry and SHALL write by hand the protocol's types, the
reading of the stream up to `data: [DONE]` with the merge of tool-call deltas, `do`, and the conversion of messages.
No library of the protocol SHALL be used: `github.com/sashabaranov/go-openai` v1.44.0 ends a stream cut off before
`data: [DONE]` with the same `io.EOF` as a finished one (`stream_reader.go`), and drops an empty `content` the
adapter sends with tool calls (`chat.go`).

#### Scenario: Pipeline: A stream that ends before it is done fails the step
- **GIVEN** a transport whose stream carries a content chunk and ends without `data: [DONE]`
- **WHEN** a step runs
- **THEN** it returns the error `the model provider's stream ended early.`

#### Scenario: Pipeline: The model's thinking reaches the watcher
- **GIVEN** a transport whose stream carries `reasoning_content` chunks and then content chunks
- **WHEN** a step runs with a watcher
- **THEN** the watcher receives messages with the reasoning so far and then the text so far, and the reply holds both

### Requirement: The budget of engine-native
Working code, without blank and comment lines, SHALL be at most: `internal/engine` 50, `internal/engine/adapter`
59, `internal/engine/registry` 27, `internal/engine/native` 488, `internal/credentials/store` 31; 655 in all. Tests
SHALL be at most: `internal/engine` 37, `internal/engine/native` 488, `internal/credentials/store` 28, the doubles
of `internal/engine/enginetest` 116 and their test 10, none in `adapter` and `registry`; 679 in all.

#### Scenario: A pull request to engine-native states its lines
- **WHEN** a pull request changes a file of one of these packages
- **THEN** its description gives the lines of working code and of tests of the package before and after, and the
  lead merges it only when neither is above its number here
