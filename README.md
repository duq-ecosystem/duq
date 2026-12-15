# Duq

Duq is a self-hosted personal AI assistant. You talk to it in Telegram; it remembers, uses tools, and acts on your
devices. It runs on your own server from one `compose.yaml` and one `.env` file. Licensed under Apache-2.0.

Status: early development.

## Prerequisites

- Docker with the Compose plugin.
- For development, also Go (the version in `go.mod`) and gcc (the tests run under the race detector).

## Quick start

Copy the example configuration and edit it:

```
cp .env.example .env
```

Set the Telegram variables in `.env`:

- `DUQ_TELEGRAM_BOT_TOKEN`: the token of your bot. Create the bot with `@BotFather` in Telegram (command `/newbot`);
  it replies with the token.
- `DUQ_TELEGRAM_OWNER_ID`: your numeric Telegram user identifier; Duq serves only this user. To find it, send any
  message to your bot before the stack is started, then run
  `curl https://api.telegram.org/bot<token>/getUpdates` and read `message.from.id`.
- `DUQ_TELEGRAM_API_URL` and `DUQ_TELEGRAM_POLL_TIMEOUT`: keep the values of `.env.example`.

Set the engine variables: `DUQ_ENGINE_NODE` is the `DUQ_NODE_NAME` of the node that runs the model;
`DUQ_NODE_ENGINE`, `DUQ_NODE_ENGINE_MODEL` and `DUQ_NODE_ENGINE_DIR` choose that node's engine, its model, and the
directory the engine works in.

Start the stack:

```
docker compose up -d --wait
```

Install the Antigravity CLI on the node's machine and sign in as root: the node runs as root and starts the CLI as
its engine.

After the stack is up, install the node as a host service (it runs as root):

```
sudo docker compose cp duq:/usr/local/bin/duq-node /usr/local/bin/duq-node
sudo duq-node install --env-file "$PWD/.env"
```

`duq-node install` returns only when the node is connected to the bus, so it returns only after the stack is running.

Send a text message to your bot in a private chat; Duq answers it.

Check that the core and the node answer (shown with the `DUQ_HTTP_PORT` and `DUQ_NODE_NAME` of `.env.example`;
use the values of your `.env`):

```
curl http://127.0.0.1:8080/health
curl http://127.0.0.1:8080/nodes/server
```

## Domains

Duq hands the work of a subject area to the specialist of a domain. Duq ships its own domains; you add one by
putting its directory into `DUQ_NODE_DOMAINS_DIR` on the node's machine and restarting the node
(`sudo systemctl restart duq-node`). A domain directory `<name>/` (lowercase letters, digits, and `-`; not `duq`, not
the name of a built-in domain) has one of two forms.

A domain whose specialist Duq runs holds two files:

- `domain.json`: `{"description": "<one line the lead sees>", "tools": [{"name": "<name>", "url": "<url>",
  "secret_env": "<VARIABLE>"}]}`. `tools` lists the domain's tool servers (Model Context Protocol over HTTP); it and
  `secret_env` are optional. With `secret_env`, the node sends the value of that variable of `.env` to the server as
  `Authorization: Bearer <value>`.
- `agent.md`: the instructions of the domain's specialist.

A domain that runs its specialist itself holds only `domain.json`:
`{"description": "<one line the lead sees>", "runner": {"url": "<url>", "secret_env": "<VARIABLE>"}}`. The runner is
a Model Context Protocol server over HTTP with one tool, `run`, that takes the argument `task` and returns the result
as text, or a tool error. Duq calls it for every task handed to the domain and gives its answer to the lead; what runs
behind it is the domain's own business. It answers within the owner's turn: longer work is accepted and reported by
the runner in its own words. `secret_env` is optional and works as for a tool server; `agent.md` and `tools` are not
allowed next to `runner`.

The node checks every domain at start and does not start with a broken one. A domain's tools and runner get
whatever is sent to them; add only a domain you trust.

## Upgrade

```
git pull
docker compose pull
docker compose up -d --wait
sudo docker compose cp duq:/usr/local/bin/duq-node /usr/local/bin/duq-node
sudo duq-node install --env-file "$PWD/.env"
```
