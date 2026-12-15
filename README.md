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

Install the Antigravity CLI on the server. Set the engine variables: `DUQ_ENGINE` and `DUQ_ENGINE_MODEL` choose the
engine and its model; `DUQ_ENGINE_RUNTIME` is the path of the CLI's executable on the server, which is mounted into
the core's container.

Start the stack:

```
docker compose up -d --wait
```

Sign the engine in once and follow what the command prints:

```
docker compose exec -it duq duq login
```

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

## Upgrade

```
git pull
docker compose pull
docker compose up -d --wait
sudo docker compose cp duq:/usr/local/bin/duq-node /usr/local/bin/duq-node
sudo duq-node install --env-file "$PWD/.env"
```
