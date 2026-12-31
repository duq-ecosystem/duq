# Architecture

Rules are numbered; cite the ID.

## Processes

| ID | Process | Runs where | Responsibility |
|---|---|---|---|
| P-1 | `duq` (core) | server, compose | The agent, one Go process: all logic, the channels, `ClientService` & Mini App HTTPS listener, the nodes' TLS listener, the nest loopback gRPC listener, persistent OpenTelemetry collector, and Duq's own keys, sealed in P-2 |
| P-2 | Postgres | server, compose | The only store of state (`events`, `users`, `channel_accounts`, `connectors`, `connector_tools`, `nodes`, `node_transfers`, `triggers`, `skills`, `secrets`, `telemetry_spans`, `telemetry_usage`) |
| P-4 | `duq-node` | client devices (Linux, Windows, Android); a host service/app, not a container | Acts on paired devices (commands, direct LAN TLS 1.3 or relay file transfers, `cua/browser` Chrome MV3 `"Duq"` tab-group bridge via `duq-node browser-bridge`, `cua/desktop` native `AT-SPI2` / `IUIAutomation` GUI control), drives native device audio (Linux PipeWire AEC, Windows WASAPI, Android hardware AEC, Opus 20 ms, ONNX `openWakeWord`), and renders the local loopback Duck HUD, `Duq Screen Frame` presence border, and system tray |
| P-8 | `duq nest` | server; a host service, not a container | Server-side host daemon ("hands" on the machine Duq is deployed on): executes host operations (`SwitchEngine` via `duq switch`, bounded server `bash` via `ExecCommand`, and headless Chromium browser automation via `cua/browser` + `EnsureBrowser`) over loopback gRPC (`DUQ_NEST_ADDR`) |
| P-5 | `duq engine` | server, compose; only for an engine with a vendor's runtime | Runs the vendor's runtime as its child on the `runtime` network, apart from every other process |
| P-6 | `duq packages` | server, compose | Runs the MCP servers published as npm and PyPI packages as its children, one process a session, on the `packages` network, apart from every other process |
| P-7 | `voice` (`duq-voice`) | server, compose | Real-time speech models (Silero VAD, GTCRN denoiser, CAM++ speaker verification, Smart Turn v3.2, GigaAM v4 ASR, Piper TTS), 20 ms Opus pacing, and `VoiceService.Brain` gRPC stream on the internal `voice` network |

P-3, the message bus, is gone with the bus; the numbers of the others are kept, as the rules and the specs cite them.

## Connections

```mermaid
flowchart TB
    subgraph outside ["Outside &amp; Owner Devices"]
        tg["Telegram Bot API"]
        tma["Owner's Telegram Mini App"]
        p4["P-4: duq-node (Linux / Windows / Android)<br/>NodeService + NodeVoiceService.Stream<br/>Duq HUD · Screen Frame · cua/desktop · LAN TLS files"]
        chrome["Owner's Open Chrome / Edge<br/>MV3 Duq Browser Bridge · yellow 'Duq' tab group"]
        prov["Model provider API<br/>(native engine)"]
        vendor["Vendor cloud<br/>(Anthropic / Google)"]
        mcp["Remote MCP &amp; A2A servers<br/>&amp; OAuth authorization servers"]
        reg["Official MCP Registry"]
        hub["duq-hub (DUQ_HUB_URL)<br/>/oauth/* · /catalog/connectors · /peers/* · /mcp"]
        otlp["Optional OTLP Collector<br/>(OTEL_EXPORTER_OTLP_ENDPOINT)"]
    end

    subgraph server_host ["Server Machine"]
        p8["P-8: duq nest (host systemd service)<br/>NestService: SwitchEngine, ExecCommand (bash),<br/>headless Chromium (cua/browser)"]

        subgraph host ["Docker Compose"]
            p1["P-1: duq (core)<br/>one Go process"]

            subgraph net_default ["default network"]
                p2[("P-2: Postgres 18<br/>events, users, channel_accounts,<br/>connectors, connector_tools, nodes, node_transfers,<br/>triggers, skills, secrets, telemetry_spans, telemetry_usage")]
            end

            subgraph net_runtime ["runtime network (P-1 &amp; P-5 only)"]
                p5["P-5: duq engine<br/>child CLI runtime (claude / antigravity)"]
            end

            subgraph net_packages ["packages network (P-1 &amp; P-6 only)"]
                p6["P-6: duq packages<br/>child npx / uvx MCP processes"]
            end

            subgraph net_voice ["voice network (P-1 &amp; P-7 only)"]
                p7["P-7: voice (duq-voice)<br/>VoiceService: Transcribe, Synthesize,<br/>Converse, Call, Stream, Brain"]
            end
        end
    end

    p1 <-->|"HTTPS long polling"| tg
    tma <-->|"HTTPS :443/:8443 (DUQ_CLIENT_PORT)<br/>Let's Encrypt TLS-ALPN-01 · ConnectRPC"| p1
    p4 <-->|"gRPC over TLS 1.3 :9090 (DUQ_NODES_PORT)<br/>SHA-256 SPKI pin + node bearer key"| p1
    chrome <-->|"Native Messaging stdio (duq-node browser-bridge)<br/>+ authenticated loopback WebSocket CDP 1.3"| p4
    p8 <-->|"loopback gRPC :9095 (DUQ_NEST_PORT)<br/>grpctunnel + nest bearer key"| p1

    p1 <-->|"SQL"| p2
    p1 <-->|"gRPC :9091 (otelgrpc)"| p5
    p5 -->|"HTTPS"| vendor
    p1 <-->|"gRPC :9092"| p6
    p1 <-->|"gRPC :9094 (traceparent)"| p7

    p1 -->|"HTTPS"| prov
    p1 <-->|"HTTPS (SSRF-guarded public dialer)"| mcp
    p1 -->|"HTTPS (public dialer)"| reg
    p1 <-->|"HTTPS (public dialer)"| hub
    p1 -.->|"OTLP/HTTP (opt-in, masked)"| otlp
```

P-1 to P-2 (SQL), to the Telegram Bot API (HTTPS, long polling), to the model provider (HTTPS), to P-5 (gRPC on the
`runtime` network, the call of a vendor's runtime), to P-6 (gRPC on the `packages` network, the input and output of a
package), and to P-7 (gRPC on the `voice` network, `Speech` and `VoiceService.Brain`). P-8 connects to P-1 on
`127.0.0.1:DUQ_NEST_PORT` authenticating with `DUQ_NEST_KEY` (`secrets.Nest()`) and serves `NestService` over a
`grpctunnel.v1` reverse tunnel (`Info`, `SwitchEngine`, `ExecCommand`, `BrowserTabs`/`BrowserSnapshot`/`BrowserAct`,
and `ScreenWindows`/`ScreenSnapshot`/`ScreenAct`). P-5 to its runtime (child process, the runtime's protocol), and the
runtime to its vendor (HTTPS). P-6 to its packages (child processes, MCP over their standard streams), which reach the
internet as they choose, npm and PyPI at their start. P-4, P-5, P-6, P-7, and P-8 have no connection to P-2: P-5, P-6,
and P-7 are each on an internal network of its own shared with P-1 alone, with no published host port and none of Duq's
secrets.

P-4 connects to P-1 on `DUQ_NODES_PORT` over TLS 1.3 with SHA-256 SPKI pinning (`DUQ_NODE_TLS_PIN`) and its node key,
multiplexing the `grpctunnel.v1` reverse tunnel (`NodeService`) and full-duplex `NodeVoiceService.Stream` (which P-1
bridges to P-7). On desktop nodes with an active GUI session, P-4 unpacks the embedded `Duq Browser Bridge` Manifest V3
extension and registers Native Messaging manifests (`duq-node browser-bridge`) so browser tasks operate inside the
owner's open Chromium-family browser within a yellow `"Duq"` tab group (`browser.ModeAuto`), falling back to
`DevToolsActivePort`/CDP attach or an isolated managed profile when no extension session is connected. P-1 serves the
embedded Telegram Mini App (`internal/webapp`) and `ClientService` (`proto/duq/client/v1`, ConnectRPC) directly over
HTTPS on `DUQ_CLIENT_PORT` using `certmagic` Let's Encrypt TLS-ALPN-01 (`shortlived` ACME profile for IP origins,
default profile for domain names), answering only requests carrying valid owner Telegram launch data
(`Authorization: tma <initData>`) or a paired node's bearer credentials
(`Authorization: node <id-or-name>:<DUQ_NODE_KEY>`). P-1's operational HTTP port
(`DUQ_HTTP_PORT`: `GET /health`, `GET /nest`, and `GET /nodes/{name}`) binds to `127.0.0.1` only.

W3C `traceparent` context propagates end-to-end across P-1, P-5, P-8, and P-4 over `otelgrpc`, across `mcpbridge` tool
calls via `_meta.traceparent`, and across P-7 `VoiceService.Brain` turns via `BrainCommand.traceparent` /
`BrainEvent.telemetry_events`, persisting masked spans and per-task token usage into `telemetry_spans` and
`telemetry_usage` (and optionally exporting over OTLP/HTTP when `OTEL_EXPORTER_OTLP_ENDPOINT` is set).

P-1 connects outward to the MCP and A2A servers the owner connected (including `subscriptions/listen` resource streams
and `a2a://tasks/updates`), to their authorization servers, to the official MCP Registry, and to the project's hub at
`DUQ_HUB_URL` (HTTPS), only at public addresses: the dialer of these connections refuses a loopback, private,
link-local, unspecified or multicast address. The hub is the project's site, a system outside this repository: the
owner's browser returns to it after a sign-in to an MCP server, authorization servers fetch Duq's client document from
it, and P-1 takes the outcome of its sign-in (`POST /oauth/outcome`), reads the curated verified connector catalog
(`GET /catalog/connectors`), and reports opt-in replica telemetry (`POST /peers/register`, `POST /peers/heartbeat`).
The stack has no message broker. Software outside this repository connects to Duq by MCP or by A2A.

### Core Layers (`P-1`)

```mermaid
flowchart TB
    root["Composition Root: cmd/duq<br/>(main.go, core.go, outside.go, install/provision)"]

    subgraph inbound ["Inbound Adapters"]
        in_ch["internal/channel/telegram &amp; internal/channel/node"]
        in_cl["internal/client (ClientService) &amp; internal/webapp (Mini App)"]
        in_vb["internal/voice/brain (VoiceService.Brain)"]
        in_api["internal/api (/health, /nest, /nodes/{name})"]
    end

    subgraph app ["Application Layer (machine-free)"]
        ag["internal/agent, internal/persona &amp; internal/evals<br/>ledger, intake, turns, 1M context &amp; observation masking,<br/>async watermark compaction, persona contours, approval, lookback, evals"]
        cm["internal/connectors/manager<br/>connect, multi-account OAuth, tool decisions, MCP/A2A subscriptions"]
        tools_app["Built-in Tool Orchestration<br/>internal/ui/tools (browser_*, screen_*, host_exec, ui_task)<br/>internal/nest/tools (bash) · internal/nodes/manager (node_*)<br/>internal/skills/tools · internal/triggers/runner"]
        disc["internal/discovery &amp; internal/approval (Gate)"]
        pair["internal/pairing &amp; internal/command/enginecommand"]
    end

    subgraph ports ["Ports (stdlib + value packages: dialog, said, tools, ui)"]
        pt["engine · channel · command · identity · journal · secrets<br/>nest · nodes · ui · tools · triggers · skills · connectors · speech"]
    end

    subgraph outbound ["Outbound Adapters &amp; Observability"]
        out_pg["Postgres stores<br/>identity, journal, secrets, connectors, nodes, triggers, skills, telemetry/postgres"]
        out_tel["internal/telemetry<br/>TracerProvider, MaskingSpanProcessor, BatchExporter, watchdog, opt-in OTLP"]
        out_eng["Engine adapters (over github.com/duq-ecosystem/engine)<br/>native, claude, antigravity, remote, mcpbridge"]
        out_mcp["Connector &amp; Geocoder adapters<br/>mcp, a2a, packages, registry, hub, identity/geocoder"]
        out_sp["Speech, Nest &amp; Nodes adapters<br/>speech/grpc, speech/tools, nest/link, nodes/link, tunnel/tls"]
    end

    root --> inbound
    root --> app
    root --> outbound
    inbound --> app
    app --> ports
    outbound -.->|"implements"| ports
```

### Live Voice, Computer Use & Telemetry Correlation

```mermaid
sequenceDiagram
    participant Owner as "Owner (Voice / Duq HUD / Telegram)"
    participant P4 as "P-4: duq-node (HUD + Frame + cua)"
    participant P7 as "P-7: duq-voice (VAD / Smart Turn / ASR / TTS)"
    participant P1 as "P-1: duq core (agent / Brain / ui_task / telemetry)"
    participant P2 as "P-2: Postgres (events + telemetry_*)"

    Owner->>P4: Speaks or submits request in Duq HUD / Telegram
    opt Live full-duplex voice on paired node
        P4->>P1: NodeVoiceService.Stream (20 ms Opus)
        P1->>P7: VoiceService.Stream
        P7->>P1: BrainEvent (utterance + traceparent + speaker_verified/smart_turn/stt_ms)
        P1->>P7: BrainCommand (streamed talker reply, specUIGate parallel trigger)
        P7-->>P4: Piper TTS Opus frames (1.5 s streaming echo shield)
    end
    P1->>P1: Start duq.turn -> ui_task (CheapEngine, pre-seeded 1st frame, vision=false default)
    P1->>P4: BrowserTabs / BrowserAct or ScreenWindows / ScreenAct (otelgrpc traceparent)
    P4->>P4: Show #FACC15 Duq Screen Frame + yellow 'Duq' Chrome tab group + Soft-Pause pointer guard
    P4-->>P1: Pruned @e1..@eN AXTree (+ optional Set-of-Marks JPEG Blob)
    P1->>P4: Scoped teardown (close temp tabs/windows, EndSession detaches chrome.debugger &amp; frame)
    P1->>P2: Append immutable events + flush masked telemetry_spans &amp; telemetry_usage
    P1-->>Owner: Final answer &amp; full inspectable trace via telemetry tool / Mini App
```

## Entities

- **Connector**: a system outside Duq that the owner connected and that Duq uses when the model decides to. Duq
  reaches a connector by MCP or by A2A; the protocol is a property of the connector, kept with it, and not a kind
  the owner chooses between. Every connector is in one list, is connected, listed and removed by the same
  actions, and its calls pass the same approval gate (`A-12`).

## Rules

- **A-1** Duq is one agent with one conversation and one owner. Everything that makes it Duq lives in P-1: the
  journal, the context of every model call, the order of turns, compaction, memory, the choice of tools. None of it
  is left to a model runtime or its vendor.
- **A-2** P-1 has three layers. Ports: one package per boundary (`engine`, `channel`, `command`, `identity`, `journal`,
  `secrets`, `nest`, `nodes`, `ui`, `tools`, `triggers`, `skills`, `connectors`, `speech`), holding interfaces, their value types and the
  constructors of those values, and no logic of its adapters. A port holds only what the application asks of it; what
  an adapter declares to the composition root and the installer, how it is built, configured, set up and signed in,
  lies in a package below the port that the application does not import (`internal/engine/adapter`,
  `internal/channel/adapter`). Application: `internal/agent`, the use cases, with `internal/persona`, Duq's boot-sealed system contours, and `internal/evals`, the behavioural drift suite and release baseline gate;
  `internal/connectors/manager`, the application of the connectors; `internal/pairing`, the pairing of the owner;
  `internal/discovery`, the discovery of tools over the port `tools`; `pkg/node`, the shared node library, which
  `cmd/duq-node` and mobile nodes run; what the node's application asks of the machine is implemented in `internal/node/host`,
  `pkg/node/local`, and `internal/node/voice`. A package that takes a port takes the port's interface and
  declares no copy of it. What the applications share lies in a package of its own that they alone import
  (`internal/toolschema`, the check of a tool's arguments). What the core's side of the nodes' tunnel and the node
  share of its protocol lies in a package of its own that they alone import (`internal/tunnel`, the metadata a node
  opens its tunnel with). What the programs and the installer that starts them agree on lies in one package that
  imports nothing of the module (`internal/programs`: the names of the commands, the flags, the exit statuses and the
  paths they share).
  Adapters: one package per implementation, below its port (`internal/engine/antigravity`); what several adapters of
  one port share lies in a package below the port that only those adapters import (`internal/engine/step`,
  `internal/engine/process`); an adapter of a store that a port declares lies below the name of what it stores
  (`internal/secrets/postgres` implements `secrets.Store`, `internal/credentials/file` and
  `internal/credentials/store` implement the keeper of an engine's sign-in that `internal/engine/adapter` declares);
  `internal/api` is the loopback HTTP adapter of the core, `internal/client` and `internal/webapp` serve `ClientService`
  and the embedded Mini App, `internal/voice/brain` drives live node speech over `VoiceService.Brain`, and a command of
  the core is a value of the port `command` the application is given (`internal/command/enginecommand`). The programs
  `cmd/duq` and `cmd/duq-node` are composition roots: they read configuration, build adapters and hand them to the
  application, and hold no use case; where an engine's sign-in is kept is decided in one function of `cmd/duq`.
  `internal/install` and `internal/provision` are composition helpers of `cmd/duq`: the installer reaches the
  environment and the network only through its options, and `internal/provision` holds the use cases of
  `duq credential`, `duq node` and `duq login`. `internal/connectors/hub` is the client of the project's hub, an
  adapter of the port `connectors.Return` as well as the hub catalog and peer metrics endpoints.
- **A-3** Imports, as the depguard rules of `.golangci.yaml` hold them; those rules are the one list of what each
  package imports, and no document repeats it. Every package under `internal/` and `cmd/` but `internal/gen`, the
  test doubles (`<port>test`, `processtest`, `screentest`) included, has a strict rule that allows exactly what it
  imports; a package without one may import no package of this module. The rules follow these principles:
  - A port imports the standard library only; `internal/engine` also imports `internal/dialog` and `internal/tools`,
    and `internal/connectors` `internal/tools`. The application imports the ports, `internal/dialog`,
    `internal/approval` and `internal/said`, never an adapter, and an adapter imports no application. A library is allowed only to the
    packages that speak it. An adapter is imported only by a composition root, by its port's registry or, when it is
    what several adapters of one port share, by those adapters. What an adapter declares (`internal/engine/adapter`,
    `internal/channel/adapter`) is imported only by the adapters and what they share, their registries,
    `internal/credentials/*`, `internal/install`, `internal/provision` and `cmd/duq`. Nothing imports a `cmd` package.
  - The ports, `internal/dialog`, `internal/approval`, `internal/agent`, `internal/evals`, `internal/connectors/manager`,
    `internal/discovery`, `pkg/node`, `internal/pairing`, `internal/command/enginecommand` and
    `internal/toolschema` reach nothing of the machine: none imports `net`, `net/http`, `os`,
    `os/exec`, `database/sql` or `syscall`; the adapters and the composition roots do.
  - `internal/gen` and gRPC/ConnectRPC are imported only by the adapters of a gRPC or ConnectRPC service
    (`internal/engine/remote`, `internal/nest/link`, `internal/nodes/link`, `internal/connectors/packages`,
    `internal/speech/grpc`, `internal/voice/brain`, `internal/client`, `internal/ui/wire`), by the nest and node daemons
    (`internal/nest/daemon`, `pkg/node`, `pkg/node/local`, `internal/node/host`, `internal/node/voice`) and by the composition roots.
  - OpenTelemetry context propagation and export (`otelgrpc`, `otlptracehttp`, `otlpmetrichttp`, `propagation`, `trace`, `sdk/trace`, `sdk/metric`) are
    wired only in `internal/telemetry`, `internal/engine/mcpbridge`, and the composition roots (`cmd/duq`, `cmd/duq-node`).
  - Nothing under `internal/engine` or `internal/install` reads the machine's environment, and `internal/install`
    uses neither `http.DefaultTransport` nor `http.DefaultClient`: each takes them from what it is given.
  - Outside tests, no file but a program's `outside.go` and the node's notification of readiness to systemd's socket
    (`internal/node/host`) names what opens a connection or a listener (a dialer, a listener, a resolver,
    `http.Transport`, a gRPC client, a pgx pool), as the forbidigo rules of `.golangci.yaml` hold it; every other
    package takes them as values. An `http.Client` may wrap a transport it is given, and its constructor refuses a
    nil one; a literal `http.Client{}` without `Transport` uses `http.DefaultTransport` unnamed, which no linter sees.
  - Every rule holds for test files as well: what a package's tests import beyond its working code is named in its
    rule, a double is imported by test files only, and a package imported only by some is imported only by them in a
    test, but in `test/integration` and `test/compose`, which import anything. A unit test imports neither `os/exec`,
    `testcontainers-go`, `github.com/jackc/pgx` nor `database/sql`, and opens no listener and no connection. The
    tests of a composition root call the function its `main` calls, given the ports in memory and the transports of
    the test.
- **A-4** A port is small: at most five methods. A capability that needs more from a boundary adds a new interface
  to the port package; it does not widen an interface unless every adapter implements the addition.
- **A-5** gRPC carries the call of a vendor's runtime, which streams its answer, from P-1 to P-5, the input and
  output of a package between P-1 and P-6, speech calls and `VoiceService.Brain` between P-1 and P-7, the loopback
  reverse tunnel from P-8 to P-1, and the TLS-pinned tunnel and audio stream a node opens from P-4 to P-1. ConnectRPC
  over HTTPS carries `ClientService` between a client and P-1. There is no message broker. Parts of one process call
  each other through ports.
- **A-6** All state is in Postgres. The journal, the table `events`, is the single source of truth of the
  conversation: rows are appended, never changed, never deleted. Every other view of the conversation is derived
  from it; operational telemetry spans and per-call usage rows live in bounded TTL-pruned tables (`telemetry_spans`,
  `telemetry_usage`). After a restart a process reads its state from Postgres; there is no reconciliation step. The one
  exception is a vendor's runtime: its own files and its sign-in are its own and lie in its volume,
  as do the files of the packages P-6 runs, the cached TLS certificates of `certmagic`, and the speech model weights
  of P-7.
- **A-7** Everything that starts a turn (a message of a channel, a live voice exchange, a connector resource signal, a
  notification of a delegated task, a webhook, a reminder) is appended by P-1 to the journal as one `input.received`
  that names its kind; the journal is the queue of inputs, and an origin it holds is a repeat. Turns run one at a time,
  in journal order.
- **A-8** The model is called by P-1: in its own process for an engine without a vendor's runtime, through P-5 for
  an engine with one. A vendor's runtime is somebody else's program: it runs as the child of P-5, in a container
  that holds no key, address or password of Duq and has no route to P-2. An MCP server published as a
  package is somebody else's program too, and runs in the same way as the child of P-6. A node runs no LLM.
- **A-9** Deployment is one static `deploy/compose.yaml`. A machine is set up and upgraded by `scripts/install.sh`, which runs
  `duq install` in the directory of the program; production is deployed by `duq deploy <commit>`, a command of the program the installation already
  holds; the deployment key can run nothing else.
- **A-10** All configuration comes from one `.env` file; `deploy/.env.example` lists every variable. Duq keeps its
  own keys itself: every key it presents to the outside (a channel's credential, a provider's key) and the hash of a
  node's key are sealed in the table `secrets`, behind the port `secrets`; `.env` holds the key that seals it, the
  database password and the key of the server's nest daemon. Who the owner is is kept in the database: no variable names a
  person.
- **A-11** The core talks to a model runtime only through the engine port, which is independent of any runtime and
  shaped for an engine that keeps no session: every call carries the whole context. A runtime's own session is a
  cache the adapter manages; its identifier is an opaque text the port returns and takes back, kept by the
  application in the journal and read by no code outside the adapter. No code outside an adapter depends on a specific runtime; switching the runtime is a
  configuration change. Engines: the Antigravity CLI and Claude, driven through the Claude Code CLI, by subscription;
  the native engine, by API, is the target. The vendor's built-in tools, system text, compaction and tool search are
  switched off.
- **A-12** P-4 and P-8 run as host services outside containers. Every tool call from every engine
  (including runtime adapters serving tools over the loopback MCP bridge `internal/engine/mcpbridge` built on
  `github.com/modelcontextprotocol/go-sdk`) passes through `internal/approval`, which wraps a `tools.Source` and
  returns a `tools.Source`; a tool marked with consequences runs only after the owner's explicit confirmation
  (`owner-approval`). A tool of a connected server is not listed to the model and no server is asked at list time:
  `internal/discovery` wraps the gate's `tools.Source` into a `tools.Provider`, finds tools by `tool_search` and calls
  them by `tool_call`, which reaches the gate as the tool it names (`tool-discovery`).
- **A-13** A scenario is verified on the production installation against the real Telegram, the real engine runtimes
  and the real model provider before its change is archived. A defect found there is fixed before the capability is
  called done.
- **A-14** The working code holds no stub: nothing a program of Duq is built from imitates a system outside this
  repository (Telegram, an engine runtime, a model provider, systemd, Docker or any other). The rule is about the
  working code, not about tests: a test answers for an outside system with what the test prepares, through the
  `http.RoundTripper` or the in-memory port it gives the code. Pull-request, merge-group, push, and release CI runs never call a
  real model or a real platform (live model behavioural evaluation runs only in the separate on-demand `workflow_dispatch` `target=evals` job). Its tests are unit tests (one process; no database, broker, container, other
  program, network or sleep), except the integration tests of `test/integration` and `test/compose`, which start
  the Postgres and Docker Compose they need, once.
- **A-15** Go is the language of the core and node, alongside the Mini App (`web/`) and the built-in speech service (`voice/`), all built and tested in this repository.
- **A-16** Every message on a gRPC stream is a Protobuf message declared under `proto/` in a versioned package, but
  the frames of the tunnel of the nodes and nest, which are the library's (`grpctunnel.v1`). A change that breaks a published
  message fails the pipeline.
- **A-17** Outward there are two protocols and no other, the two protocols of a connector: MCP for a tool that acts
  at once (and resource updates via `subscriptions/listen`), A2A for a task handed to a system with its own agents,
  whose outcome returns as an input of the journal. Internal speech communication between `P-1` and `P-7` runs
  exclusively on the private `voice` network. A third-party MCP server is connected by its address, or by the package
  it is published as, without code. Skills follow the Agent Skills format. There is no plugin format of Duq's own.
- **A-18** Nothing polls. A thing that happens later arrives as an event. The one exception is the long polling of an
  outside API that offers nothing else, named in the design of its change, as the Telegram Bot API's `getUpdates`.
- **A-19** Where an industry standard or a maintained library exists, it is used: OpenTelemetry for telemetry and for
  the form of a model message, MCP, A2A, Agent Skills. The OpenTelemetry API is the telemetry port; Duq declares none
  of its own.
- **A-20** Long-term memory is behind the `memory` port; Hindsight is the main provider; another provider is another
  adapter. Memory is not part of the context assembly of A-1 until its capability says how.
- **A-21** The task board is an external MCP server (the project's `duq-hub` by default, or any MCP tracker) reached by MCP. Duq keeps no board of its own and contains no board-specific code.
- **A-22** `models.json` is the one place that names a model and states a fact of one: for each of the levels
  `default`, `cheap` and `strong`, the model of every engine adapter, and, for a model whose engine is bounded by it,
  its context window and its longest answer as the provider publishes them. The core calls the model of the level
  `default` for primary turns and may call `cheap` or `strong` concurrently for internal capabilities; no model is
  configured.
- **A-23** A platform's identifier is never the key of a person: a person is a user of the `identity` port, and a
  platform's identifier is the key of that person's account in a channel. A channel adapter does not know who the owner
  is; the application resolves the sender of every inbound message through the `identity` port before the message is appended to
  the journal.
- **A-24** Duq is one whole: the brain, its keys and its doors are one process. Everything that talks to people is
  an adapter of the port `channel` (including `internal/channel/node` for paired voice nodes), everything that acts on a machine is behind the `nest` or `nodes` ports, every key is
  behind the port `secrets`; adding a channel, a node or a key adds an adapter or a row, never a process.
- **A-25** Real-time audio pacing, VAD, Smart Turn, and speech ONNX models stay in P-7 (`duq-voice`); P-1 keeps the
  single-turn Postgres ledger (`events`), `VoiceService.Brain` client (`internal/voice/brain`), paired node registry (`nodes`), and owner approval gate (`A-12`).
- **A-26** Every client reaches the core only through `ClientService` (`proto/duq/client/v1`), served directly over
  HTTPS by the core via `certmagic` (Let's Encrypt TLS-ALPN-01 on `DUQ_CLIENT_PORT`, `shortlived` profile for IP
  origins). A chat command, a model's tool, and a handler of `ClientService` call the same action and hold no logic of
  their own.

## Stack

| Concern | Choice |
|---|---|
| Language | Go (core, node, nest), TypeScript + Preact (Mini App in `web/`), Python + ONNX Runtime (speech service in `voice/`) |
| Browser & Desktop UI | [`github.com/duq-ecosystem/cua`](https://github.com/duq-ecosystem/cua) (`CGO_ENABLED=0` CDP + Manifest V3 Chrome tab-group bridge, Linux `AT-SPI2`/X11/Wayland, Windows `IUIAutomation`) |
| Engine Runtimes | [`github.com/duq-ecosystem/engine`](https://github.com/duq-ecosystem/engine) (Antigravity ACP, Claude Code `stream-json`, Native OpenAI SSE) |
| Database | Postgres 18 |
| Messages | Protobuf, checked by Buf (gRPC and ConnectRPC) |
| Specs | OpenSpec, schema `spec-driven` |
| Checks | `golangci-lint` (includes `gofmt` and `go vet`), `buf lint` and `buf breaking`, `govulncheck`, `go test -race`, `vitest` (`web/`), `pytest` (`voice/`), diff & nightly mutation testing (`gremlins`, `Stryker`, `mutmut`), `openspec validate --strict`, `gitleaks`, SonarQube Cloud |
| CI | GitHub Actions (strict three-minute immediate cutoff) |

## Open questions

None.
