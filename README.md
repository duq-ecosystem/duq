# Duq

[![ci][ci-badge]][ci]
[![License](https://img.shields.io/github/license/duq-ecosystem/duq)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/duq-ecosystem/duq)](go.mod)

Duq is a self-hosted personal AI assistant. You talk to it in Telegram — by text, voice, photos, or files — or in live
full-duplex voice and shared desktop chat on devices running `duq-node`, and manage it from its Telegram Mini App. It
runs on your own server from one `compose.yaml` and one `.env` file. Licensed under Apache-2.0.

Today Duq:

- **Talks and collaborates in Telegram**: streams formatted answers and thinking blocks, uses rich replies (reactions,
  quoted replies, spoilers, polls, stickers), joins quarantined group chats and forum topics with persistent per-topic
  sessions, tracks your current location and timezone when shared, and sends or receives photos and files.
- **Holds live full-duplex voice calls across devices**: runs wake-word and on-demand voice calls over `duq-node` on
  Linux (`amd64`/`arm64`), Windows (`amd64`), and Android with echo cancellation, streaming GTCRN speech denoising,
  single-owner voiceprint verification, instant barge-in, and proactive speech backed by built-in `duq-voice`.
- **Operates browsers and desktop GUIs (`cua`)**: controls a headless server browser and bounded host `bash` via
  `duq nest`, and operates paired desktop nodes directly inside your already-open Google Chrome window in an isolated
  yellow `"Duq"` tab group (`Duq Browser Bridge` Manifest V3 extension) as well as native Linux (`AT-SPI2` / X11 /
  Wayland) and Windows (`IUIAutomation`) applications — with compressed `@e1..@eN` accessibility trees, Set-of-Marks
  vision, a yellow `Duq Screen Frame` presence border, Duck HUD step guidance, two-phase mouse takeover, and direct LAN
  TLS 1.3 or relay multi-gigabyte file transfers.
- **Connects tools, agents, skills, and triggers safely**: connects remote and packaged (npm and PyPI) MCP servers with
  keyless multi-account OAuth sign-in (including one-click curated Google Workspace), delegates tasks to A2A agent
  systems, follows declarative Agent Skills, runs persistent time and event triggers without polling, and gates every
  action with consequences behind explicit owner approval.
- **Observes itself end-to-end**: persists W3C-correlated OpenTelemetry traces and exact multi-step token accounting
  (`input`, `output`, `cache_read`, `cache_write`, `reasoning`) in Postgres across restarts with secret/media masking,
  optional OTLP export, behavioural drift evaluations (`duq eval`), operational failure alerts, and a direct-HTTPS
  Telegram Mini App (Let's Encrypt TLS-ALPN-01, working on either an IP address or a domain).

Long-term memory, book narration, document authoring, music, smart-home, shopping, standalone native chat clients, and
gated release workflows remain planned (`docs/capabilities.md`).

![Duq's first message: Hello! I'm Duq, and I've just come up on version 0.0.0.0. Here's what you can do now:
Write to me in Telegram in plain text, and I'll answer. Talk as long as you like: I keep our whole conversation,
remember it after a restart, and summarise the old parts myself when it gets long. Keep me private: only you can talk
to me, and anyone else is told I'm private. Whenever I come up on a new version, I'll tell you what it
brought.](docs/images/first-greeting-0.0.0.0.png)

The first message Duq sent, on version 0.0.0.0.

## Prerequisites

- A Linux machine with Docker and the Compose plugin.
- A Telegram bot: create it with `@BotFather` in Telegram (command `/newbot`); it replies with the bot's token.

## Install

On the machine Duq will live on, run:

```
curl -fsSL https://raw.githubusercontent.com/duq-ecosystem/duq/master/scripts/install.sh | sudo sh
```

It installs the latest release of Duq into `/opt/duq` and asks only what it cannot know:

- which channel you talk to Duq in, chosen from a menu (today: `telegram`);
- the token of your bot;
- which engine Duq runs on, chosen from a menu with the arrow keys;
- who you are: open the link it prints in Telegram; the person who does becomes Duq's owner.
  Anybody else who writes to the bot is told that Duq is private.

Duq runs on one of three engines:

- `antigravity`: the Antigravity CLI, by subscription. The installer installs the CLI when it is missing and signs it
  in on the CLI's own screen: open the link the CLI shows and enter its code there.
- `claude`: Claude through the Claude Code CLI, by your Claude subscription. The installer installs the CLI when it is
  missing and runs its sign-in on the CLI's own screen: open the link the CLI shows and enter its code there. Then paste
  the token the CLI prints into the installer's question.
- `native`: Duq's own engine, which calls a model by API (DeepSeek). The installer asks for the provider's API key.

A sign-in to an MCP server returns through the project's hub (`DUQ_HUB_URL`), which also serves the curated catalog of
verified connectors: an installation needs no domain for OAuth callbacks, and its Telegram Mini App is served directly
by the core over Let's Encrypt TLS-ALPN-01 (working on either an IP address or a domain). A vendor CLI runs in a
container of its own, `engine`, which has no access to Duq's database or keys. The bot's token and the provider's key
are kept sealed in Duq's database; `.env` holds neither.

Then it starts Duq and its server `nest` daemon, and Duq writes to you in Telegram. Send a text, voice note, photo, or
file to your bot in a private chat, open the `Duq` menu button to manage connectors, OAuth accounts, keys, tools,
skills, telemetry, nodes, and engines in the Mini App, or pair a Linux, Windows, or Android device running `duq-node`
(automatically signed and auto-upgraded on new releases) for live hands-free voice, desktop Duck HUD chat, file
transfers, and browser/desktop computer use. A command you send, `/start` included, reaches Duq as a command, and Duq
decides whether to answer it.

Run the same command again to upgrade; it keeps your configuration in `/opt/duq/.env` and asks nothing. To switch an
installation to another engine, name it in the command (or use `/engine` in chat):

```
curl -fsSL https://raw.githubusercontent.com/duq-ecosystem/duq/master/scripts/install.sh | sudo DUQ_ENGINE=native sh
```

Check that the core, the server `nest` daemon, and any paired client node answer (shown with `DUQ_HTTP_PORT` from
`deploy/.env.example`; use the values of your `.env`):

```
curl http://127.0.0.1:8080/health
curl http://127.0.0.1:8080/nest
curl http://127.0.0.1:8080/nodes/laptop
```

## How it works

```mermaid
flowchart LR
    owner(["Owner"]) <-->|"Telegram Bot API<br/>text, voice, media, topics, approvals"| core
    owner <-->|"Telegram Mini App<br/>HTTPS (TLS-ALPN-01) · ClientService"| core
    node["duq-node (P-4, Linux / Windows / Android)<br/>live voice, Duq HUD, LAN/relay files,<br/>Chrome MV3 'Duq' tab group &amp; desktop UI (cua)"] <-->|"gRPC over TLS 1.3<br/>SPKI pin + node key"| core

    subgraph server ["Your server"]
        nest["duq nest (P-8, host service)<br/>bounded bash, headless Chrome (cua),<br/>duq switch"] <-->|"loopback gRPC<br/>nest key"| core

        subgraph compose ["Docker Compose"]
            core["duq, the core (P-1)<br/>one Go process: journal, turns, persona,<br/>ui_task, approval gate, secrets, telemetry"]
            core <-->|"SQL"| pg[("Postgres 18 (P-2)<br/>events, sealed secrets, nodes,<br/>skills, triggers, telemetry")]
            core <-->|"gRPC · runtime net"| engine["duq engine (P-5)<br/>antigravity or claude CLI"]
            core <-->|"gRPC · packages net"| packages["duq packages (P-6)<br/>npm &amp; PyPI MCP servers"]
            core <-->|"gRPC · voice net"| voice["duq-voice (P-7)<br/>VAD, Smart Turn, GTCRN, CAM++, GigaAM, Piper"]
        end
    end

    core -->|"HTTPS"| provider["Model provider<br/>native engine"]
    core <-->|"HTTPS · MCP &amp; A2A"| mcp["Remote MCP &amp; A2A servers<br/>tools, subscriptions, delegated tasks"]
    core <-->|"HTTPS"| hub["duq-hub<br/>OAuth return &amp; verified catalog"]
```

Everything that makes Duq what it is lives in the core (`P-1`): the append-only journal of the conversation, the
boot-sealed persona, the context of every model call, background watermark compaction, the single approval gate
(`A-12`), persistent OpenTelemetry spans and token usage, and the sealed keys. Every input — a chat message, a live
voice exchange, a time or connector event trigger, a delegated A2A task update, an operational self-observation notice,
or the signal of a new version — is a fact of the journal, which is also the queue of inputs. Tools of connected MCP
servers are discovered on demand via search rather than dumped into every prompt, and pass through the same approval
gate as built-in tools. Multi-step browser and desktop UI workflows run on the `cheap` engine tier inside a pre-seeded
native MCP loop (`ui_task`) powered by [`github.com/duq-ecosystem/cua`](https://github.com/duq-ecosystem/cua), keeping
raw accessibility trees and screenshots out of the main conversation history. Packaged MCP servers (`P-6`), subscription
CLI runtimes (`P-5`), and real-time speech inference (`P-7`) each run in isolated containers on dedicated internal
networks with no route to Postgres and none of Duq's keys. A model runtime is replaceable behind one port (`default`,
`cheap`, and `strong` levels from `models.json`, over [`github.com/duq-ecosystem/engine`](https://github.com/duq-ecosystem/engine))
and keeps nothing Duq depends on. `docs/architecture.md` states the processes, their connections, and the rules the
linter enforces; `docs/capabilities.md` lists what Duq does today and what is planned.

## Development

Development needs Go (the version in `go.mod`), gcc (the tests run under the race detector), Node.js (for `web/`),
Python 3.12 with `uv` (for `voice/`), and Docker. Every CI/CD run finishes within a strict three-minute limit. The
commands are listed in `AGENTS.md`, section Commands. To propose a change, read `CONTRIBUTING.md`. Everybody who takes
part follows `CODE_OF_CONDUCT.md`.

[ci-badge]: https://github.com/duq-ecosystem/duq/actions/workflows/ci.yaml/badge.svg?branch=master
[ci]: https://github.com/duq-ecosystem/duq/actions/workflows/ci.yaml
