# AGENTS.md

## Project overview

Duq is a self-hosted personal AI assistant. The user talks to it in Telegram; it remembers, uses tools, and acts on
the user's devices. Any developer can deploy it on their own server. Licensed under Apache-2.0.

Development is spec-driven: every capability is specified as an OpenSpec change before any code is written.

## The first rule: CI/CD takes three minutes at most

Every run of CI/CD ends within three minutes of the event that started it, and a push to `master` is on production
within three minutes of the push. A run that takes longer fails. This is the owner's rule, and nothing weighs against
it.

- Whatever you add (a test, a check, a dependency, a tool, a step) you add within this limit: read what the runs of
  your pull request took before it and after it, and state both in the pull request.
- What does not fit is made faster, or runs beside the others. A check is never removed or weakened for it, the limit
  is never raised, and nothing is checked twice.
- All of CI/CD is the one file `.github/workflows/ci.yaml`: no script, action or workflow beside it.

## Repository structure

| Path | Contents | Read when |
|---|---|---|
| `docs/architecture.md` | Processes, connections, architecture rules `A-*`, open questions `Q-*` | Before any design or code decision |
| `docs/capabilities.md` | Capability map with IDs and status | To find a capability or its ID |
| `docs/design-system.md` | Visual language, color tokens, typography, and spacing for the Mini App (`web/`) and `duq-hub` board | Changing client UI styling |
| `docs/images/first-greeting-0.0.0.0.png` | The picture in `README.md`: the first message Duq sent, on version 0.0.0.0, a keepsake, never replaced | Changing what `README.md` shows |
| `openspec/specs/<capability>/spec.md` | Current requirements of a capability; changed only by archiving a change | Before touching that capability |
| `openspec/changes/<change>/` | A change in progress: `proposal.md`, spec delta, `tasks.md`, optional `design.md` | While working on that change |
| `openspec/config.yaml` | The OpenSpec schema and the context every artifact is written in | Changing how changes are written |
| `.agents/skills/`, `.claude/skills/` | The OpenSpec skills `openspec-*`, generated and not tracked | To run a workflow step |
| `CONTRIBUTING.md` | How an outside person reports a problem and proposes a change | Changing the workflow or a boundary below |
| `SECURITY.md` | Supported versions and how to report a vulnerability privately | Changing how releases are published |
| `CODE_OF_CONDUCT.md` | The conduct expected in the project's spaces and how to report a breach | Changing how conduct is reported |
| `.github/ISSUE_TEMPLATE/`, `.github/PULL_REQUEST_TEMPLATE.md` | The forms of a bug report and a capability proposal, the links for a question and a vulnerability, the checklist of a pull request | Changing what a reporter or a contributor is asked |
| `scripts/install.sh` | The install command of `README.md`: takes `duq` out of the image beside the program, renames it over the program and runs `duq install` in its directory | Changing how a machine is set up |
| `deploy/compose.yaml` | The stack: Postgres, the core, the profile `runtime` (the service `engine` on its own network with the core), `packages` (npm and PyPI MCP servers on its own network), and `voice` (`duq-voice` on its own network); `DUQ_HTTP_PORT` on `127.0.0.1`, `DUQ_NODES_PORT` (TLS 1.3 for nodes), and `DUQ_CLIENT_PORT` (HTTPS via `certmagic` for Mini App and `ClientService`) | Changing a service of the stack |
| `deploy/.env.example` | Every variable of the configuration, with a placeholder and its rules; the one list the installer asks from | Adding or changing a variable |
| `deploy/embed.go`, `deploy/env.go` | `compose.yaml` and `.env.example` embedded for the installer; the one rule of a line of `.env`: its variables (`Variables`) and its text in the lines of `.env.example` (`Env`) | Changing what an installation holds or how a `.env` is read |
| `Dockerfile` | The image of the core, the node, the embedded Mini App (`web/dist`), Node.js and uv (which run the packages), and the Python/ONNX speech runtime (`voice/` in `/opt/duq-voice`); its `ARG BUILDER` is the one place of the Go image | Changing how the programs are packaged |
| `.github/workflows/ci.yaml` | The whole of CI/CD, in this one file and no script beside it. Every job is killed immediately at three minutes from `run_started_at` and a run that reaches the limit fails; nothing is checked twice. A pull request: `check` (commits, contract, linter, vulnerabilities, specs, secrets), `tests` in three parts, `web`, `voice`, `mutation-diff`, and `mirror` side by side, then `analysis` (SonarQube Cloud + `diff-cover` + `checked` gate). A merge group: `checked`, and the same checks only when `master` has moved since. A push to `master`: `release` (pre-release edge image and deployment without a GitHub release), `compile` (the caches the next pull requests start from). A manual `workflow_dispatch`: `release` by default on `master` (aggregates commits since the last tag, creates the versioned GitHub release and `:latest` image, and deploys it), `target=mutation` (same as nightly `schedule`: 18-shard full `mutation` sweep + `mutation-report` summary and 14-day artifact), or `target=evals` (separate on-demand `evals` job running `duq eval --json` concurrently against the live model provider + 14-day `evals-report` artifact) | Changing a check, the deployment or how a version is released |
| `commitlint.config.mjs` | The template of a commit message as commitlint checks it: the types, the scope, the note of a released commit, and the text a refusal ends with | Changing a type of commit or the template |
| `lefthook.yml` | Fast sub-second local `commit-msg` and `pre-commit` git hooks (`Co-Authored-By`, `commitlint`, `openspec validate`, `test/specs`) | Changing local git hook checks |
| `sonar-project.properties` | The code analysis of SonarQube Cloud, run by the job `analysis` of `ci.yaml`: the project, what is source and what is a test, where the coverage of the tests is read | Changing what the code analysis reads |
| `.golangci.yaml` | The linter: formatting, the forbidden calls, the import rules of `A-3`, which hold for test files too (a package's strict rule names what its tests import besides, and one rule `only-<package>` for each package below that only some import, each double among them), the bounds on code size | Changing a linter rule or an import rule |
| `proto/buf.yaml`, `proto/buf.gen.yaml` | The Buf lint and breaking rules of `proto/`, and the generation of `internal/gen` | Retiring a message or changing code generation |
| `cmd/duq` | The core and its composition root, with its commands (`healthcheck`, `login`, `pair`, `credential`, `node`, `nest`, `engine`, `packages`, `install`, `switch`, `deploy`, `eval`); `main` calls one function, given all the program takes of the machine: the environment is read in `main.go` alone and what opens a connection or a listener, and the stack and the machine an installation is run through, are built in `outside.go` alone; where an engine's sign-in is kept is decided in one place, `credentials` (`login.go`): nowhere, the file of the engine's directory for an adapter with a runtime, the store of secrets otherwise; `client_status.go` aggregates live voice and paired node status for `ClientService`; `install` and `switch` work in the directory of the program, and no variable of Duq reaches a program the installer starts (`install.go`); the core builds and runs every added channel, a registered one whose credential is kept and in which the owner has an account, the default one first (`channel.go`) | Working on the core |
| `cmd/duq-node` | The node's composition root, with `duq-node install` and `duq-node browser-bridge`: its configuration and its wiring, no adapter; `main` calls one function, given all the program takes of the machine: the dial of the core and the path of the program (`outside.go`) | Working on the node |
| `internal/version` | The build revision, set by the linker; `VERSION`, the version of the build, and `notes/<version>.md`, what each version brought told to a user; the pipeline writes both into the build from the tags and the GitHub releases, never by hand, a raise of `major` apart | Changing how the programs know their version |
| `internal/dialog` | The values of a conversation: messages, their parts and roles, the message of one text part (`TextMessage`), the parts of a tool call and of its response (`ToolCalled`), the usage of a call | Changing the form of a message |
| `internal/said` | A text of Duq in pieces, its own words and the words it did not write (`Ours`, `Theirs`), and the one frame that quotes the others' (`Framed`, `FramedWithin`) | Putting words of a server, a tool or a failure into a text of Duq |
| `internal/engine` | The engine port (`A-11`): what a model call takes and returns, the errors every adapter names, the one rule of a step its caller stopped (`Stopped`); interfaces, values, their constructors and that rule only; how an adapter is built and signed in is `internal/engine/adapter` | Changing what every engine adapter offers |
| `internal/engine/adapter` | What an engine adapter declares to the composition root and the installer: whether a context is within what its one request carries (`Fits`, the one bound of the context: the bytes of the adapter's `Text` against its `RequestBytes`, the runtime's own or what the `Window` of its model carries), how it is configured, set up and signed in (the steps of the runtime's own sign-in, `RuntimeSignInSteps`, told to the owner before that sign-in runs once, `RuntimeSignIn`, then Duq's question, asked until its answer is accepted, `Login`), the sign-in by a secret (`Secret`) and the kept secret of a step (`Config.KeptSecret`); imported only by the engine adapters, `internal/engine/process`, `internal/engine/registry`, `internal/engine/enginetest`, `internal/credentials/*`, `internal/install`, `internal/provision` and `cmd/duq`; never by the application | Changing how an engine adapter is built, set up or signed in |
| `internal/engine/enginetest` | An engine, a sign-in dialogue and a keeper of a sign-in in memory; the script of a step's model calls (`Script`) and the engine that plays it (`Scripted`); the contract of an engine (`Contract`) and of a keeper of a sign-in (`CredentialsContract`), each one suite of tests; imported by tests only | Testing code that uses an engine |
| `internal/engine/step` | What every engine adapter shares of a step: its bound in time (`Timed`) and what the model has written so far, its text dropped at a tool call (`Written`); imported only by `internal/engine/native`, `internal/engine/claude`, `internal/engine/antigravity` and `internal/engine/process` | Changing how an adapter bounds a step or reports the model's message |
| `internal/engine/process` | What the adapters of a vendor's runtime share: a started runtime, a process of `internal/child` whose errors and exit are logged (`Start`), the frame of a kept runtime and its bridge (`Kept`), a runtime's own sign-in on the owner's terminal (`SignIn`); imported only by `internal/engine/claude`, `internal/engine/antigravity` and `internal/engine/process/processtest` | Changing how an adapter starts or stops its runtime |
| `internal/engine/process/processtest` | The process of the tests of the adapters of a vendor's runtime; imported by tests only | Testing an adapter that starts a runtime |
| `internal/child` | A started program (`Process`): the leader of a process group of its own that is killed whole; imported only by `internal/engine/process` and `internal/connectors/packages` | Changing how Duq starts or stops a program |
| `internal/engine/antigravity` | The Antigravity CLI adapter, spoken to in ACP; `testdata/<case>.jsonl`, what the adapter and the real runtime wrote to each other on production, each file naming the runtime's version in its first line, replayed by the adapter's tests (`replay_test.go`) | Changing how the core talks to the Antigravity CLI |
| `internal/engine/claude` | The Claude Code CLI adapter, spoken to in stream-json; `signin.go` declares the steps of the sign-in, runs `claude setup-token` on the owner's terminal and reads nothing of it, then asks for the token it printed in Duq's field, takes the answer without its white space and lets the CLI alone refuse it | Changing how the core talks to the Claude Code CLI |
| `internal/engine/mcpbridge` | The MCP bridge that offers a step's gated tools to a vendor's runtime behind a bearer token: served on the listener it is created with (`New`), the loopback one `Loopback`, opened by the `Listen` of the adapter's configuration, in the adapters and `processtest.Bridge`, which serves it in the test's process, in their tests; started with the first offer of tools and kept for every later step; imported only by `internal/engine/process`, `internal/engine/claude` and `internal/engine/antigravity` | Changing how runtime adapters expose Duq's tools over MCP |
| `internal/engine/transcript` | The text of a conversation's history that an adapter of a vendor's CLI gives its runtime; imported only by `internal/engine/claude` and `internal/engine/antigravity` | Changing what a CLI runtime is given of the context |
| `internal/engine/native` | The native engine adapter: one chat completion call per step to the model provider | Changing how the core talks to a model provider |
| `internal/engine/registry` | The engine adapters by name; the only importer of an engine adapter; imported only by `cmd/duq` | Adding an engine adapter |
| `internal/engine/remote` | The engine port over gRPC: the client the core calls and the server `duq engine` serves; imports no adapter; imported only by `cmd/duq` | Changing how the core reaches a vendor's runtime |
| `internal/atomicfile` | The replacement of a file whole | Changing how Duq replaces a file |
| `internal/credentials/file` | The sign-in of an engine with a runtime, in the file `credential` of the engine's directory; imported only by `cmd/duq` | Changing where a runtime's sign-in is kept |
| `internal/credentials/store` | The sign-in of an engine without a runtime, in the row `engine/<adapter>` of the store of secrets; imported only by `cmd/duq` | Changing where an engine's key is kept |
| `internal/environment` | The reader of a configuration struct from the variables a lookup returns; the one place that reads `env` tags, which refuses a struct holding a variable in a field that is not exported; the types whose value is checked when it is read: `Positive`, `Seconds`, `NonNegative`, `AbsolutePath`, `WebAddress`, `Origin` (`https://<host>` without a path) | Changing how a program reads its variables |
| `internal/models` | The table of models (`A-22`), `models.json`, the only place that names a model and states its context window; imported only by `cmd/duq` and `internal/engine/remote` | Changing a model or adding an engine adapter |
| `internal/channel` | The channel port: a place people talk to Duq in; an input under the platform's own identifier, a text sent one message at a time (`Send` of a part, which tells whether more follow); `Plain`, the Markdown that shows a text as it is written, which every text of Duq that no model wrote is sent as; what an adapter declares to the installer is `internal/channel/adapter` | Changing what every channel adapter offers |
| `internal/channel/adapter` | What a channel adapter declares to the composition root and the installer: how it is built, its menu line, its credential question, its texts; imported only by the channel adapters, `internal/channel/registry`, `internal/install` and `cmd/duq`, never by the application | Changing how a channel adapter is built or installed |
| `internal/channel/channeltest` | The contract of the channel port as one suite of tests (`Contract`), run on a channel with the platform's side of it (`Platform`), which the tests of every channel adapter's package run on the channel the adapter builds; the channel in memory that passes it, is the platform's side of itself and records every call to its platform; imported by tests only | Testing code that uses a channel, changing the port, or adding a channel adapter |
| `internal/channel/registry` | The channel adapters by name (`Adapters`), one line each, of which the core runs every added one; the only importer of a channel adapter; imported only by `cmd/duq` | Adding a channel adapter |
| `internal/channel/telegram` | The Telegram adapter | Changing how the core talks to Telegram |
| `internal/channel/node` | The `node` channel adapter for delegated voice tasks (`Enqueue` -> `Receive`) and proactive node speech (`Send` -> `Speech.Converse`); imported only by `cmd/duq` | Changing how delegated tasks or answers reach a voice node |
| `internal/voice/brain` | The `VoiceService.Brain` gRPC stream client driving live node speech (`CheapEngine`, direct parallel `ui_task`, `ask_agent`, `CommitTalk`, `NotifyApprovalDone`); imported only by `cmd/duq` | Changing live voice brain orchestration |
| `internal/command` | The command port: a command of the core (`Command`), with the line a channel's menu shows beside its name (`Description`), its call (`Call`), its reply (`Reply`) and a reply's choice (`Choice`); `Keeper`, a command that keeps the secret of a call before the journal is given the call; `Redactor`, a command that keeps the secrets of a message that calls none and hides them from the journal and the model | Changing what every command of the core offers |
| `internal/command/commandtest` | A command in memory that records its calls; imported by tests only | Testing code that runs a command |
| `internal/command/enginecommand` | The command of the core `/engine` (`New`); imported only by `cmd/duq` | Changing how the owner switches the engine |
| `internal/identity` | The identity port (`A-23`): users, their accounts in channels, the one owner, `Allowlist`, `Locations`, and `Geocoder` | Changing who Duq knows or how owner location is stored |
| `internal/identity/geocoder` | Keyless HTTP `identity.Geocoder` adapter over Open-Meteo and Nominatim using an injected `http.RoundTripper`; imported only by `cmd/duq` | Changing place/coordinate geocoding or timezone lookup |
| `internal/pairing` | The pairing of the owner by a code sent in the channel (`Code`, `Owner`), on the port `identity.Identity` it is given; reaches nothing of the machine; imported only by `cmd/duq` | Changing how the owner is paired |
| `internal/identity/identitytest` | The contract of the identity port as one suite of tests, and the identity in memory that passes it; imported by tests only | Testing code that uses the identity, or changing the port |
| `internal/identity/postgres` | The identity in the tables `users` and `channel_accounts`; imported only by `cmd/duq` | Changing those tables |
| `internal/secrets` | The secrets port: the store of the keys Duq presents to the outside, each named by a `Name`, `<kind>/<name>`, a value built only by `Channel`, `Engine`, `Node`, `Nest`, `NodesTLS`, `Hub`, `OAuthProvider`, and, from the identity of a connector, `Connector` and `OAuth`; a secret of a connector (`Name.Of`) is held only while its connector is kept: `Put` refuses it otherwise (`ErrNoConnector`), and the removal of the connector removes it | Changing what the store of secrets offers |
| `internal/client` | The `ClientService` ConnectRPC handlers and launch-data auth interceptor; holds no business logic, imports no store or adapter (`A-26`) | Changing what `ClientService` serves |
| `internal/webapp` | Embeds and serves the built Mini App (`web/dist` -> `internal/webapp/dist`) | Changing how the Mini App is embedded |
| `web/` | Telegram Mini App in TypeScript + Preact + Vite (`@connectrpc/connect-web`, `vitest`); built in `Dockerfile` and tested in CI | Changing the Mini App UI |
| `voice/` | Built-in Python/ONNX real-time speech service (`duq-voice`: GigaAM v4, Piper, Silero VAD, Smart Turn v3.2) packaged inside `DUQ_IMAGE` (`Dockerfile`) and tested in CI | Changing server-side STT, TTS, VAD, or `StreamHub` |
| `internal/speech` | The speech port (`Speech`: `Transcribe`, `Synthesize`, `Converse`), with `internal/speech/grpc` (gRPC client to `P-7`), `internal/speech/tools` (`voice_synthesize`, `voice_transcribe`, `voice_converse`, `set_reply`), and `internal/speech/speechtest` | Changing speech port methods or built-in speech tools |
| `internal/secrets/postgres` | The store of secrets in the table `secrets`, each value sealed under `DUQ_STORE_KEY` and bound to the name of its row, so renamed only by `Sealer.Reseal`; a secret of a connector references its row of `connectors` (`secrets.connector`), which deletes it with the connector and refuses it without one; imported only by `cmd/duq` | Changing the table `secrets` or the sealing |
| `internal/secrets/secretstest` | The contract of the secrets port as one suite of tests, and the store in memory that passes it, of a database that keeps no connector: the secrets of connectors are kept in memory by `connectorstest.Store.Secrets`; imported by tests only | Testing code that uses the store of secrets, or changing the port |
| `internal/journal` | The journal port (`A-6`) | Changing how facts of the conversation are kept |
| `internal/journal/journaltest` | The contract of the journal port as one suite of tests, and the journal in memory that passes it; imported by tests only | Testing code that uses the journal, or changing the port |
| `internal/journal/postgres` | The journal in the table `events`; imported only by `cmd/duq` | Changing the table `events` |
| `internal/telemetry` | Built-in OpenTelemetry instrumentation (`TracerProvider`, `MaskingSpanProcessor`, non-blocking `BatchExporter`, span ring buffer, optional `MeterProvider`, `slog` correlation, boundary wrappers, `Snapshot`/`Failures`/`Trace`, and unified `telemetry` tool); imported only by `internal/telemetry/postgres` and `cmd/duq` | Changing telemetry metrics, traces, masking, or snapshots |
| `internal/telemetry/postgres` | Postgres adapter implementing `telemetry.Writer` and `telemetry.Reader` over `telemetry_spans` and `telemetry_usage` with idempotent span inserts, `percentile_cont(0.95)` SQL aggregates, and batched TTL purging; imported only by `cmd/duq` and tests | Changing persistent telemetry storage or SQL queries |
| `internal/nest` | The nest port (`P-8`): server-side host daemon contract (`Nest` interface: `Version`, `SwitchEngine`, `ExecCommand` with `ExecRequest` and `ExecResult`, plus `Browser` and `Screen` interfaces), `Key` parser (`ParseKey`), `ErrNotConnected`, `RemoteError` | Changing what the core asks of the server's nest daemon |
| `internal/nest/nesttest` | In-memory `Memory` and `Contract` suites for `nest.Nest`, `nest.Browser`, and `nest.Screen`; imported by tests only | Testing code that uses `nest.Nest`, `nest.Browser`, or `nest.Screen` |
| `internal/nest/link` | The core's side of the reverse tunnel opened by `duq nest` (`NestService`), authenticating against `secrets.Nest()` and serving `BrowserTabs`/`BrowserSnapshot`/`BrowserAct` and `ScreenWindows`/`ScreenSnapshot`/`ScreenAct`; imported only by `cmd/duq` and `internal/nest/daemon` tests | Changing how the core reaches `duq nest` |
| `internal/nest/daemon` | Machine-free application of `duq nest`: connects to the core over loopback gRPC, signals readiness, answers `Info`, and executes `SwitchEngine`, `ExecCommand`, `BrowserTabs`/`BrowserSnapshot`/`BrowserAct`, and `ScreenWindows`/`ScreenSnapshot`/`ScreenAct`; imported only by `cmd/duq` | Working on `duq nest` |
| `internal/nest/host` | The nest's side of the server machine: `Installation.Switch` (`duq switch`), `Installation.Exec` (`bash -c` / `sh -c` with bounded timeout, output, and process-group kill), `Readiness` (`NOTIFY_SOCKET`), `InstallUnit` (`duq-nest.service` + retires legacy server `duq-node.service`), `EnsureBrowser` (idempotent Debian/Ubuntu headless Chrome/Chromium host provisioning during `duq nest install`), `NewBrowser` (headless managed `cua/browser` with persistent `browser-profile`), and `NewScreen` (`cua/desktop` against virtual display); `internal/nest/host` and `pkg/node/local` are the only importers of `github.com/duq-ecosystem/cua`; imported only by `cmd/duq` | Changing how `duq nest` acts on the server host |
| `internal/nest/tools` | Built-in server `bash` tool (`Consequences: false`) over `nest.Nest`; imported only by `cmd/duq` | Changing Duq's built-in server `bash` tool |
| `internal/nodes` | The nodes port: what the core asks of a paired client node (`Browser` and `Screen` ports included); the values `Name` and `Key`, each built only by its parser (`ParseName`, `ParseKey`), the one check of a node's name and of a key's form; what the store keeps of a node's key (`Key.Hash`) | Changing what the core asks of a node |
| `internal/nodes/nodestest` | The contract of the nodes port as one suite of tests (`Contract`, on what a `Peer` answers, plus `Browser` and `Screen` doubles), and the nodes in memory that pass it, connected by `Connect`; imported by tests only | Testing code that uses the nodes, or changing the port |
| `internal/nodes/link` | The nodes port over the stream a node opens, on the port `secrets.Store` and the library's registry of tunnels, plus `NodeVoiceService.Stream` bridging; imported only by `cmd/duq`, and by the tests of `pkg/node`, which join the node to it | Changing how the core reaches a node |
| `internal/nodes/postgres` | Paired node metadata (including user display `title` and capabilities) in Postgres; imported only by `cmd/duq` | Changing the `nodes` table |
| `internal/tunnel` | The metadata a node opens its tunnel with (`NameHeader`, `KeyHeader`, `KeyScheme`), and `internal/tunnel/tls` (self-signed TLS 1.3 cert + SHA-256 SPKI pin for `DUQ_NODES_PORT`) | Changing what a node presents or verifies when opening its tunnel |
| `pkg/node` | Shared machine-free node core library: `NodeService`, reverse tunnel + reconnect, `Voice` / `VoiceController` (wake-word and on-demand call mode), `FileStore`, `DirectTransfer`, `ActionRunner`, `BrowserRunner`, `ScreenRunner`, `HudSnapshot`, `ParseInvite`, `Claim`, and `DownloadAndVerifyTarget`; imported by `cmd/duq-node`, `internal/node/voice`, `pkg/node/local`, and external mobile nodes (`duq-android`) | Working on shared node logic |
| `pkg/node/local` | Shared local host and TLS client helpers over `internal/node/host` and `internal/tunnel/tls` (`ClientCredentials`, `NewFiles`, `NewActions`, `NewBrowser` / `InstallBrowserExtension` / `ServeBrowserBridge` for `cua/browser` auto/extension-bridge, attach, and managed modes, `NewScreen` for `cua/desktop` wired to Duck HUD step highlights and mouse/stop takeover) for `pkg/node` composition roots; one of the only two importers of `github.com/duq-ecosystem/cua` (with `internal/nest/host`) | Working on local file/action/browser/screen/TLS helpers for nodes |
| `internal/node/host` | The node's side of the machine: `Installation`, `Readiness` (`NOTIFY_SOCKET`, `listenLoopback`), `InstallUnit`, and `HudServer` (loopback HTTP+SSE+WebSocket Duck HUD with `HudServer.BeginAct` for `ActDomain`/`ActState`/`ActStep`/`ActTarget`/`stop_act` takeover, ConnectRPC `ClientService` proxy, embedded UI, and Windows tray/overlay); imports `internal/atomicfile`, `internal/programs`, and `internal/gen/duq/client/v1`; imported only by `cmd/duq-node` and `pkg/node/local` | Changing what the node does outside its process or the HUD server |
| `internal/node/voice` | Native voice audio, wake-word, and Linux desktop HUD/tray adapter for `duq-node`: Linux PipeWire echo-cancel + CGO `libopus.so.0` + ONNX `openWakeWord`, CGO-free Windows (`windows/amd64`) Win32 COM WASAPI (`AudioCategory_Communications` + `AUTOCONVERTPCM`) + `opus.dll` + `onnxruntime.dll` (`OrtApi` vtable) + `EnsureWindowsVoiceAssets` auto-bootstrap, and `dlopen` GTK3/WebKit2GTK/AppIndicator Duck HUD (`OpenDesktop`); imported only by `cmd/duq-node` | Changing device audio, Opus framing, wake-word, or Linux HUD on `duq-node` |
| `internal/ui` | Library-agnostic browser and desktop screen domain values (`Tab`, `Window`, `Element`, `Rect`, `Snapshot`, `Action`, `ActRequest`, `ActResult`, `ErrUnavailable`); stdlib only (`A-3`) | Changing browser or screen domain types |
| `internal/ui/wire` | Protobuf <-> `internal/ui` wire conversions (`duq.ui.v1`); imported only by `internal/nest/link`, `internal/nest/daemon`, `internal/nodes/link`, and `pkg/node` | Changing UI protobuf wire mapping |
| `internal/ui/tools` | Built-in browser (`browser_tabs`, `browser_snapshot`, `browser_act`), desktop screen (`screen_windows`, `screen_snapshot`, `screen_act`), target-pinned `host_exec`, and pre-seeded single-step native MCP `ui_task` (`CheapEngine` UI-Executor with scoped tab/window teardown) tools (`Consequences: false`) routing across `nest` and paired `nodes` and attaching `vision=true` JPEG `tools.Blob` frames; imported only by `cmd/duq` | Changing built-in browser, desktop screen, or delegated `ui_task` tools |
| `internal/tools` | The tools port (`A-17`): a tool carries its `Call`; `ProviderFunc`, the provider of a function that lists, the one place a name becomes a tool, which every provider is made as | Changing what a tool provider offers |
| `internal/triggers` | Persistent time (`at`, `every`, `cron` + `time/tzdata`) and connector `event` triggers port (`Store`, `ValidateAndPrepare`, `Advance`, `NextCron`, `MatchesEvent`); stdlib only | Changing trigger models, schedules, or matching rules |
| `internal/triggers/triggerstest` | In-memory `Store` and `Contract` suite for `internal/triggers`; imported by tests only | Testing code that uses `triggers.Store` |
| `internal/triggers/postgres` | `triggers.Store` backed by Postgres (`triggers` table with `FOR UPDATE SKIP LOCKED` claiming); imported only by `cmd/duq` | Changing trigger persistence queries |
| `internal/triggers/runner` | Event-driven `Runner` (`context.WithDeadline` without polling, `A-18`), `OnSignal` coalescing windows, and core tools (`trigger_create`, `trigger_list`, `trigger_update`, `trigger_delete`); imported only by `cmd/duq` | Changing trigger scheduling, coalescing, or trigger tools |
| `internal/skills` | Declarative Agent Skills port (`SKILL.md` YAML frontmatter + Markdown body + text `references/`, forbidding executable `scripts/`, 4-method `Store` per `A-4`, `Prepare`, `ResolveReference`); stdlib only (`A-3`) | Changing skill validation, frontmatter normalization, or store contract |
| `internal/skills/skillstest` | In-memory `Store` and `Contract` suite for `internal/skills`; imported by tests only | Testing code that uses `skills.Store` |
| `internal/skills/postgres` | `skills.Store` backed by Postgres (`skills` table, empty out of the box); imported only by `cmd/duq` | Changing skill persistence queries |
| `internal/skills/tools` | Four static core skill tools (`skill_save` and `skill_delete` with `Consequences: true` and `Card`, `skill_list` and `skill_read` with `Consequences: false`; `Tools`); imported only by `cmd/duq` | Changing built-in skill tools |
| `internal/tools/toolstest` | The contract of the tools port and the recording provider in memory; imported by tests only | Testing code that uses tools, or changing the port |
| `internal/toolschema` | The input schema of a tool built from the struct of its arguments (`For`, `Read`, `AtLeast`) and the check and decode of a call's arguments against a tool's input schema (`Check`, `Decode`), by `jsonschema-go`; imported only by `internal/agent`, `internal/discovery`, `internal/connectors/manager`, `internal/nest/tools`, `internal/nodes/manager`, `internal/skills/tools`, `internal/triggers/runner`, `internal/telemetry`, and `internal/ui/tools` | Changing how a tool's schema is built or its arguments are checked |
| `internal/discovery` | The discovery of tools: `tool_search`, `tool_describe` and `tool_call` over the deferred tools, surfacing non-empty `tools.Group.Note` and `instructions` without mutating `engine.Request.System`; imported only by `cmd/duq` | Changing how the model finds and calls a server's tools |
| `internal/approval` | The single safety gate (`A-12`): `NewGate`; `Gate.ForTurn`, the view of a turn, through which a call of a tool with consequences is a `Pending` given to the step's function; `Gate.ExecuteApproved`, the approved call; imported only by `cmd/duq`, `internal/agent` (which holds the gate itself), `internal/evals`, and in tests by `internal/discovery`, `internal/nest/tools`, `internal/nodes/manager`, `internal/speech/tools`, and `internal/ui/tools` | Changing how tool calls are gated |
| `internal/connectors` | The ports of the connected MCP servers and of the return of a sign-in (`Return`, `ErrReturn`); `Connector.ID`, the identity the store gives a connector and by which every write that follows a read names it; and `RefusalError`, the error and its description an authorization server ended a sign-in with, as it sent them; what a server did instead of what it was asked is a value of the port `Servers` (`Failure`: its cause, and `Refused` for a 401 alone), apart from its error, which is Duq's own failure; a server is reached at its address or by the package it is published as (`Package`), which the port `Packages` runs; the store keeps the connectors (`Store`) and what the owner decided of their tools (`Decisions`), nothing a server says of them; `Session`, an open session with a server, which its holder keeps: every request to the server is made in it, and it tells when the server says its list of tools changed and when it ended; they import the standard library and `internal/tools` only | Changing what Duq keeps of a server or asks of it |
| `internal/connectors/manager` | The application of the connectors, with its tools and the commands `/connect`, `/connectors` and `/key`, which keeps its key when the message is handed over; `New` takes `Dependencies`, what the manager is built from (`Catalog` for the curated list), and `Config`; the waits of the OAuth sign-ins under way, in memory (`SignIns`: no entry of a wait that ended), each taking its outcome through `connectors.Return`, while the link of a sign-in under way is kept by the store, whose conditional write (`Store.SetSignIn`) decides which of two sign-ins of one connector stands; `Start`, which ends the sign-ins a core before left under way; provider-level multi-account OAuth grants (`oauth-provider/<key>`, `accounts.go`) shared across sibling connectors, surfacing connected accounts in `tools.Group.Note`, `tools.Group.Instructions`, and uniform per-tool `account` selection; the sessions of the connected servers, per `(connector, account)`, held in memory until the server ends them and opened through `Manager.sessionForAccount` alone, with the list of the server's tools read through `Manager.listing` alone (`lists.go`), closed by `Close`; imported only by `cmd/duq` (and `internal/client` tests) | Changing what the owner connects or how the model is given a server's tools |
| `internal/connectors/connectorstest` | The contracts of the store of connectors, of the decisions about their tools and of the secrets that go with a connector (`Contract`, given the store of secrets of the same database; in memory `Store.Secrets`), of the servers (`ServersContract`) and of the registry (`RegistryContract`), each as one suite of tests, and the store, the servers and the registry in memory that pass them, and the return of a sign-in in memory (`Return`); imported by tests only | Testing code that uses the store of connectors, the servers or the registry, or changing a port |
| `internal/connectors/postgres` | The store of connectors in the tables `connectors`, with the identity of each (`id`) and the link of the sign-in under way to it (`sign_in`), and `connector_tools`, the owner's decision about a tool by its name; imported only by `cmd/duq` | Changing those tables |
| `internal/connectors/mcp` | The client of the connected MCP servers, those with an address and those published as packages, whose programs it is given by the port `connectors.Packages`; the only importer of `golang.org/x/oauth2`; imported only by `cmd/duq` | Changing how the core talks to an MCP server |
| `internal/connectors/a2a` | The client of connected A2A agent systems (`github.com/a2aproject/a2a-go/v2`), discovering `/.well-known/agent-card.json`, exposing `send_task`, `get_task`, `list_tasks`, and `cancel_task`, streaming background task updates over `a2a://tasks/updates` without polling, and delegating non-A2A endpoints to MCP `connectors.Servers`; imported only by `cmd/duq` | Changing how the core delegates tasks to an A2A agent system |
| `internal/connectors/packages` | The port `connectors.Packages` over gRPC: the client the core calls (`Client`) and the server `duq packages` serves (`Server`), which runs a package by `npx` or `uvx` (`Spawn`); imported only by `cmd/duq` | Changing how a package is run |
| `internal/connectors/registry` | The client of the official MCP Registry; imported only by `cmd/duq` | Changing how the catalogue is read |
| `internal/connectors/hub` | The client of the project's hub, the site outside this repository where the browser returns after a sign-in: `connectors.Return` over `POST /oauth/outcome`, the curated connector catalog (`GET /catalog/connectors`), and peer registration/heartbeat (`POST /peers/*`); imported only by `cmd/duq` | Changing how the core talks to `duq-hub` |
| `internal/persona` | Boot-sealed multi-contour persona compiler (`Compile` -> `Compiled.Agent` `<= 3600 B` and `Compiled.Talker` `<= 1200 B`, capability-gated sections, Truth vs. Will `Disagree & Commit`); stdlib only, imported only by `internal/agent` and `internal/evals` | Changing Duq's character, epistemic/volitional stance, or spoken/written system contours |
| `internal/evals` | Machine-free 7-case multi-turn behavioural evaluation suite (`Run`), quantitative drift scorer (`Report`, `CaseReport`), embedded baseline (`baseline.json`, `DefaultBaseline`), and release gate (`Compare`, `WriteTable`); imported only by `cmd/duq` | Changing behavioural evaluations, drift scoring, or `baseline.json` |
| `internal/agent` | The application (`New`, `Start`, `Run`, `Notify`; `Parts`, `Limits`, `Version`), one file per part: `agent.go` (builds, starts, runs), `ledger.go` (the one appender of the journal and its fold), `intake.go` (takes what arrives and runs nothing; a command of the core is an input of the kind `command`, its words given to its `Keeper` first), `command.go` (the step of the turn of a command: the command run between the turn's start and its end, its failure told; a reply of a command, sent message by message), `notice.go` (the core's notice, an input the model answers), `signal.go` (resource update signals), `events.go` (every event's stored form and fold, the kinds of input declared in one `kinds` table), `context.go` (what the model is given), `turns.go` (the runner: the turns in the journal's order, a command's among them; a step, its compaction and the delivery of its answer, recorded message by message), `calls.go` (tool call wrapping), `joining.go` (offers the running step the messages that join its turn), `approval.go` (the cards of the default channel, an approved call recorded as started before it runs), `chats.go` (`manage_chats` allowlist/room policy tool), `lookback.go` (`journal` history search tool and turn summaries), `media.go` (`send_file` media tool), `rich.go` (`chat_action` rich channel tool), `telemetry.go` (span/metric recording), `greet.go`, `live.go`, `silence.go`, `trigger.go`; the texts `compaction.md`, `version.md` | Changing how an input becomes an answer |
| `internal/api` | The inbound HTTP adapter: `GET /health`, `GET /nest`, and `GET /nodes/{name}`, and nothing else; imported only by `cmd/duq` | Changing what the core serves over HTTP |
| `internal/install` | `duq install`, `duq switch` and `duq deploy`; it reaches the environment and the network only through its options | Changing what the installer, the switch or the deployment does |
| `internal/install/compose` | The ports `Stack` and `Machine` of `internal/install` on Docker Compose and the host: the one place where the installer starts a program, with the environment it is given and an empty standard input, but a dialogue in a container, which reads the installer's, and a command of `InCore`, which reads its text; imported only by `cmd/duq` | Changing how the installer runs a command |
| `internal/install/screen` | The installer's terminal (`For`), and Duq's screens of an engine's sign-in (`ForSignIn`), which show the steps of a runtime's own sign-in before it (`Steps`), and of a pairing (`ForPairing`), styled on a terminal and plain without one; every question is one mechanism: the field stays, its check is shown while it runs, a refusal is shown under it (`Ask`) | Changing what the installer shows |
| `internal/install/screen/screentest` | The terminal emulator (`github.com/vito/midterm`) a screen's drawing is read off; imported only by the tests of `internal/install/screen` and `test/compose` | Testing what a screen shows |
| `internal/provision` | The use cases of `duq credential`, `duq node` and `duq login`: the one read of the channel's credential (`Credential`) and its check, the hash of a node's key, the engine's sign-in (`SignIn`: the steps and the runtime's own sign-in, then Duq's question); `cmd/duq` parses the flags and opens the store; imported only by `cmd/duq` | Changing `duq credential`, `duq node` or the order of a sign-in |
| `internal/release` | The public key of the releases, and whether a program was signed with it (`Verify`): `duq deploy` and a node's upgrade take no other | Changing how a program is signed or what is verified |
| `internal/programs` | What `duq`, `duq-node` and the installer agree on: the names of the commands the installer runs, the flags `--status` (a fact Duq keeps), `--accepted` (a question to a system outside Duq, asked by an installer on a terminal alone), `--name`, `--key` and `--env-file`, the exit statuses `StatusNo` (3) and `StatusInterrupted` (130), the line an error that ends a program is told on (`TellError`), the paths `/health`, `/nest` and `/nodes/<name>`; imports nothing of this module; imported only by `internal/api`, `internal/install`, `internal/install/compose`, `internal/nest/host`, `internal/node/host`, `cmd/duq` and `cmd/duq-node` | Changing a name the programs and the installer share |
| `internal/gen` | Go code generated from `proto/` | Never edited by hand |
| `internal/migrations` | The schema of the core's database as embedded goose migrations, applied at start: SQL, and one of Go (`identified.go`), which seals the secrets it renames again by the `Reseal` that `Up` is given | Adding or changing a table |
| `proto/` | Protobuf message declarations: `ClientService`, `EngineService`, `NestService`, `PackagesService`, `NodeService`, `NodeVoiceService`, `VoiceService`, and `duq.ui.v1` shared UI messages (`proto/duq/ui/v1`) | Adding or changing a gRPC or ConnectRPC message |
| `tools/deps/go.mod`, `tools/gitleaks/go.mod` | Separate modules that pin the versions of the development tools | Updating a tool |
| `test/integration` | Integration tests that start one Postgres for the whole run: the migrations, the contract suites against the adapters of Postgres, the built programs, the vendors' CLIs; nothing under `-short` | Changing a migration, an adapter of Postgres, or what a program does with a system outside it |
| `test/compose` | Tests of the image, of `deploy/compose.yaml` (Postgres and the services `engine` and `packages` become healthy) and of the installer on the real Docker Compose; nothing under `-short` | Changing `deploy/compose.yaml` or `Dockerfile` |

## Commands

```
npx --yes @fission-ai/openspec@2.4.1 init --tools antigravity,claude    # create the skills under .agents/ and .claude/
go build ./...                                                     # compile and type-check
go tool -modfile=tools/deps/go.mod golangci-lint run               # lint, format, architecture rules
go tool -modfile=tools/deps/go.mod buf lint proto
go tool -modfile=tools/deps/go.mod buf generate proto --template proto/buf.gen.yaml  # after any change under proto/
go tool -modfile=tools/deps/go.mod govulncheck ./...
go tool -modfile=tools/gitleaks/go.mod gitleaks git .
docker build --build-arg REVISION=$(git rev-parse HEAD) -t ghcr.io/duq-ecosystem/duq:$(git rev-parse HEAD) .  # the image the stack tests use
go test -short -race -count=1 ./...                                # the unit tests; need only the Go toolchain and gcc
go test -race -count=1 -v ./...                                    # all tests, as the pipeline runs them; needs Docker, gcc, curl, the image above and the network to the Claude CLI's download
npx --yes @fission-ai/openspec@2.4.1 validate --all --strict
docker compose --file deploy/compose.yaml --env-file .env up -d --wait  # run the stack from .env at the root
```

## Workflow

1. One change delivers one capability from `docs/capabilities.md`. The change name is the capability ID.
2. `openspec-propose` writes the change. It is approved before any code is written.
3. `openspec-apply-change` implements it by TDD (Kent Beck, Canon TDD), in this cycle:
   1. list the scenarios to cover;
   2. turn exactly one of them into a test;
   3. run it and see it fail for the reason expected;
   4. write only the code that makes it and every earlier test pass;
   5. refactor, apart from step 4, with the tests green;
   6. repeat from 2 until the list is empty.
4. `openspec-verify-change` checks that the code does exactly what the spec says and nothing more.
5. The change is deployed, and every scenario of its spec delta is verified on the production installation against the
   real Telegram, the real engine runtimes and the real model provider (`A-13`). A defect found there is fixed before
   the capability is called done.
6. `openspec-archive-change` moves the requirements into `openspec/specs/`.

A change must leave an implementer with no open question. Its spec delta states what the user observes; its proposal
states what is stored (every table, with the reason it exists) and what is deliberately absent; its design names every
mechanism. Every requirement has at least one scenario. Scenario titles are unique; a scenario is verified on the
production installation, or, when its title starts with `Pipeline:`, by a pipeline run.

## Commit messages

The subject of every commit is `<type>(<change>): <sentence>`: `<change>` is the OpenSpec change of the commit, or
a word for what it touches when it has none; `<sentence>` says what is different now. The pipeline refuses a pull
request with a commit of another form (`commitlint.config.mjs`), and reads the type to release: this is the one
place where a change says whether the person who talks to Duq observes it.

| Type | The commit | Released as |
|---|---|---|
| `feat` | gives the person who talks to Duq a capability Duq had none of, which the project owner has called a new one; the number of rows of `docs/capabilities.md` it took says nothing of it | `minor` raised by one |
| `improve` | widens, finishes or changes a capability Duq already has, in an OpenSpec change and a row of its own too: one more kind of server to connect is `improve` | `patch` raised by one |
| `fix` | makes Duq do what its requirements in force already said | `fix` raised by one |
| `refactor`, `test`, `docs`, `spec`, `ci`, `build`, `chore` | changes nothing the person observes: the code's form, a test, a document, an OpenSpec artifact or its archive, the pipeline, the build, the rest | nothing |

A raised part returns the parts after it to `0`. `major` rises only on the project owner's word.

A pull request is short: it brings one change the person observes, and is merged as soon as it is done, not gathered
with the next one. Its merge goes to production at once as an edge build, while a manual `workflow_dispatch` release on
`master` aggregates all commits since the last tag into one versioned release, raising the part of the highest type
among them. The change
the person observes is one commit of the type `feat`, `improve` or `fix`; the other commits of the pull request are of
the types that release nothing. The body of that commit is the note of its version, which Duq tells its owner and the
GitHub release shows: lines in English, each one thing the person can do now or notices, in Duq's voice ("I", "you"),
not what changed in the code. Trailers (`Co-Authored-By`) come after the body and are not part of the note. A commit of
another type may have any body.

```
feat(voice-messages): a voice message is understood and answered

- You can send me a voice message: I hear it and answer it as I answer a text.
```

```
improve(external-connectors): a server's tools are read from the server each time

- I read the tools of a connected server from the server itself, so a tool it added is there at once.
```

```
fix(owner-approval): a late press on a card no longer stops Duq

- A press on an approval card that is already closed no longer stops me.
```

```
refactor(core-structure): the commands of the core are values
```

## Boundaries

**Always:**

- Work inside one OpenSpec change. No change directory — no code edit.
- Implement only what the approved spec delta and `tasks.md` state.
- For new behaviour, write the failing test first and see it fail for the right reason. A regression test of behaviour
  that already works may pass on its first run; never break working code to make a test red.
- Cover every scenario of the spec delta whose subject is logic of this repository with a unit test beside the code.
- Write unit tests by default (the test pyramid). A unit test runs in the test's process and passes in any order and
  in parallel. In it, a port of this repository is replaced by its in-memory implementation from the package
  `<port>test` beside it; a program is tested by calling the function its `main` calls; an HTTP handler is called
  with `httptest.NewRecorder`; an HTTP client is given a `http.RoundTripper` of the test; a gRPC pair is joined by
  `bufconn`; time passes by the fake clock of `testing/synctest`.
- Write an integration test only for what a unit test cannot show, and only in two packages: `test/integration` (the
  migrations, an adapter of Postgres by its port's contract suite; one Postgres for the whole run) and `test/compose`
  (the image, `compose.yaml`, the installer on the real Docker Compose). Both start nothing under `go test -short`.
- Work in your own worktree and branch when another agent works in the repository. Before editing a file, read the
  open pull requests: a file another pull request rewrites is not edited until that pull request is merged; a small
  edit to a file another pull request also touches is made on your own branch and carried over at the rebase. A
  pull request lives no longer than two days: an older one is finished and merged, or closed, and work larger than
  that is cut into pull requests of that size. A branch reaches `master` only by a pull request with its checks
  green, through the merge queue (`gh api graphql` with the mutation `enqueuePullRequest`), which rebases it onto
  `master`, runs the checks there and merges; the branch is not updated by hand. GitHub deletes the merged branch.
- Keep state that must survive a restart in Postgres, in exactly one place.
- Raise on an unexpected condition. Fail fast.
- Read timeouts, names, URLs, paths, and thresholds from configuration. Each constant has exactly one source.
- Use a maintained library or a standard when one exists; name it in the change.
- Write the minimum code that satisfies the spec.
- Update spec and code in the same change. A mismatch between `openspec/specs/` and the code is a defect.
- Write everything in English: code, comments, specs, docs, commit messages.
- Declare every gRPC message in `proto/` (`A-16`).
- Pin every GitHub Action by commit hash and every container image by digest.

**Stop and report instead of deciding:**

- The spec does not say what to do, or two parts of it disagree.
- The work needs a mechanism the change does not name: timer, timeout, limit, retry, cache, queue, table, flag, filter,
  check.
- The work touches an open question `Q-*` in `docs/architecture.md`.
- The work needs a new dependency, a new process, or a new table that the change does not list.

**Never:**

- Write secrets, keys, tokens, personal data, real hostnames, IP addresses, or personal names into any file or commit
  message, but the address of the project's hub as the value of `DUQ_HUB_URL` in `deploy/.env.example`, the one value
  every installation takes as it is. Read the value from an environment variable and add the variable to
  `deploy/.env.example` with a placeholder.
- Add a mechanism the change does not name.
- Layer a guard, reconciliation, deduplication, or retry over a defect. Fix the place where the defect originates.
- Add a fallback path, a silent default, or a degraded mode.
- Wait with `sleep` or a guessed pause in code or tests. Wait for an event, a signal or a condition; in a test, use an
  injected fake clock. Long polling of an external API, a health check, and waiting for readiness with the tool's own
  mechanism (`docker compose up --wait`) are allowed when the change's design names them.
- Keep restart-surviving state in process memory, or store one fact in two places.
- Leave dead code, commented-out code, debug output, or `TODO` notes.
- Add a setup step beyond the install command of `README.md` and the questions it asks.
- Edit files under `openspec/specs/` directly; they change only when a change is archived.
- Derive a requirement from an older codebase or from "common practice". Requirements come from the project owner.
- Write a test that names a specific adapter or is skipped for one.
- Write a test of `duq deploy`. The deployment is verified by the pipeline run that deploys.
- Write a test that reads the text of `deploy/compose.yaml`, `deploy/.env.example` or `scripts/install.sh`. What they do
  is verified on the real Docker Compose by `test/compose` and on the production installation.
- Write, outside `test/integration` and `test/compose`, a test that is not a unit test: one that starts a container,
  Docker or any other program (`os/exec`), talks to a database or a message broker, opens a network connection or a
  listener (the loopback address included), sleeps, writes a file outside `t.TempDir()`, reads the machine's
  environment, or depends on the order of tests. No container per test or per package, no embedded database or
  broker, no mocking framework.
- Put a stub into the working code (`A-14`): nothing a program of Duq is built from imitates Telegram, an engine
  runtime, a model provider, systemd, Docker or any other system outside this repository. A test may answer for an
  outside system with what it prepares.
- Depend on a specific model runtime outside its adapter (`A-11`).
