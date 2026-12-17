# Duq

[![ci](https://github.com/duq-ecosystem/duq/actions/workflows/ci.yaml/badge.svg?branch=master)](https://github.com/duq-ecosystem/duq/actions/workflows/ci.yaml)
[![License](https://img.shields.io/github/license/duq-ecosystem/duq)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/duq-ecosystem/duq)](go.mod)

Duq is a self-hosted personal AI assistant. You talk to it in Telegram; it remembers, uses tools, and acts on your
devices. It runs on your own server from one `compose.yaml` and one `.env` file. Licensed under Apache-2.0.

Status: early development.

## Prerequisites

- A Linux machine with Docker and the Compose plugin.
- A Telegram bot: create it with `@BotFather` in Telegram (command `/newbot`); it replies with the bot's token.

## Install

On the machine Duq will live on, run:

```
curl -fsSL https://raw.githubusercontent.com/duq-ecosystem/duq/master/scripts/install.sh | sudo sh
```

It installs the latest release of Duq into `/opt/duq` and asks only what it cannot know:

- the token of your bot;
- which engine Duq runs on, chosen from a menu with the arrow keys;
- who you are: open the link it prints in Telegram; the person who does becomes Duq's owner.
  Anybody else who writes to the bot is told that Duq is private.

Duq runs on one of three engines:

- `antigravity`: the Antigravity CLI, by subscription. The installer installs the runtime when it is missing.
- `claude`: Claude through the Claude Code CLI, by your Claude subscription. The installer installs the CLI when it is
  missing.
- `native`: Duq's own engine, which calls a model by API (DeepSeek).

Then it starts Duq and its node. When the engine is not signed in yet, Duq signs it in with you in Telegram: it sends
you the sign-in link of the CLI, or asks for the provider's API key; send back what it asks for, and Duq deletes your
message at once. The installer shows each step and ends when the engine is signed in. Duq then writes to you in
Telegram. Send a text message to your bot in a private chat; Duq answers it.

Run the same command again to upgrade; it asks nothing and keeps your configuration in `/opt/duq/.env`. To switch an
installation to another engine, name it in the command:

```
curl -fsSL https://raw.githubusercontent.com/duq-ecosystem/duq/master/scripts/install.sh | sudo DUQ_ENGINE=native sh
```

Check that the core and the node answer (shown with the `DUQ_HTTP_PORT` and `DUQ_NODE_NAME` of `deploy/.env.example`;
use the values of your `.env`):

```
curl http://127.0.0.1:8080/health
curl http://127.0.0.1:8080/nodes/server
```

## How it works

```mermaid
flowchart LR
    owner([Owner]) <-->|Telegram| core
    subgraph server [Your server]
        core["duq, the core<br/>one Go process"]
        core -->|child process| runtime["Model runtime<br/>antigravity, claude or native"]
        core <-->|SQL| pg[("Postgres<br/>the only store of state")]
        core <-->|NATS| nats{{"NATS JetStream<br/>the inbox and the bus"}}
    end
    node["duq-node<br/>acts on its machine"] <-->|NATS| nats
```

Everything that makes Duq what it is lives in the core: the journal of the conversation, the context of every model
call, the order of turns, the compaction of a long conversation. A model runtime is replaceable behind one port and
keeps nothing Duq depends on. `docs/architecture.md` states the processes, their connections and the rules the linter
enforces; `docs/capabilities.md` lists what Duq does today and what is planned.

## Development

Development needs Go (the version in `go.mod`), gcc (the tests run under the race detector) and Docker. The commands
are listed in `AGENTS.md`, section Commands. To propose a change, read `CONTRIBUTING.md`.
Everybody who takes part follows `CODE_OF_CONDUCT.md`.
