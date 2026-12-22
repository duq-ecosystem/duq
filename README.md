# Duq

[![ci][ci-badge]][ci]
[![License](https://img.shields.io/github/license/duq-ecosystem/duq)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/duq-ecosystem/duq)](go.mod)

Duq is a self-hosted personal AI assistant. You talk to it in Telegram, and it answers as it writes. It runs on your
own server from one `compose.yaml` and one `.env` file. Licensed under Apache-2.0.

Status: early development. Today Duq talks and uses the tools of the MCP servers you connect: memory and actions on
your devices are planned (`docs/capabilities.md`).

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
- the public address of Duq, `https://<domain>`, which you may leave empty: Duq needs it to sign in to an MCP server
  that asks for a sign-in in the browser, and the domain's DNS record must point to the machine. For an address it
  asks whether Duq serves it itself: yes, and Duq takes the ports 80 and 443 and obtains the certificate; no, and it
  prints what your own web server forwards to Duq. Without an address it asks again at the next run;
- who you are: open the link it prints in Telegram; the person who does becomes Duq's owner.
  Anybody else who writes to the bot is told that Duq is private.

Duq runs on one of three engines:

- `antigravity`: the Antigravity CLI, by subscription. The installer installs the CLI when it is missing and signs it
  in on the CLI's own screen: open the link the CLI shows and enter its code there.
- `claude`: Claude through the Claude Code CLI, by your Claude subscription. The installer installs the CLI when it is
  missing and runs its sign-in on the CLI's own screen: open the link the CLI shows and enter its code there. Then paste
  the token the CLI prints into the installer's question.
- `native`: Duq's own engine, which calls a model by API (DeepSeek). The installer asks for the provider's API key.

A CLI runs in a container of its own, `engine`, which has no access to Duq's database or keys. The bot's token and the
provider's key are kept sealed in Duq's database; `.env` holds neither.

Then it starts Duq and its node, and Duq writes to you in Telegram. Send a text message to your bot in a private
chat; Duq answers it, the answer growing as it is written. A command you send, `/start` included, reaches Duq as a
command, and Duq decides whether to answer it.

Run the same command again to upgrade; it keeps your configuration in `/opt/duq/.env` and asks nothing, except the
public address of an installation that has none. To switch an installation to another engine, name it in the command:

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
        core <-->|SQL| pg[("Postgres<br/>the only store of state<br/>and of sealed keys")]
        core -->|gRPC| engine["engine container<br/>antigravity or claude CLI"]
    end
    core -->|HTTPS| provider["Model provider<br/>native engine"]
    node["duq-node<br/>acts on its machine"] -->|gRPC, with its key| core
```

Everything that makes Duq what it is lives in the core: the journal of the conversation, the context of every model
call, the order of turns, the compaction of a long conversation, the keys. Every input, a message or the notice of a
new version, is a fact of the journal, which is also the queue of inputs. The tools of the MCP servers you connect are
not given to the model with every call: the model finds the one a request needs by a search over their names and
descriptions, and calls it through the same confirmation as any other tool. A model runtime is replaceable behind one
port and keeps nothing Duq depends on. `docs/architecture.md` states the processes, their connections and the rules
the linter enforces; `docs/capabilities.md` lists what Duq does today and what is planned.

## Development

Development needs Go (the version in `go.mod`), gcc (the tests run under the race detector) and Docker. The commands
are listed in `AGENTS.md`, section Commands. To propose a change, read `CONTRIBUTING.md`.
Everybody who takes part follows `CODE_OF_CONDUCT.md`.

[ci-badge]: https://github.com/duq-ecosystem/duq/actions/workflows/ci.yaml/badge.svg?branch=master
[ci]: https://github.com/duq-ecosystem/duq/actions/workflows/ci.yaml
