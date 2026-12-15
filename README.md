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

Start the stack:

```
docker compose up -d --wait
```

After the stack is up, install the node as a host service (it runs as root):

```
sudo docker compose cp duq:/usr/local/bin/duq-node /usr/local/bin/duq-node
sudo duq-node install --env-file "$PWD/.env"
```

`duq-node install` returns only when the node is connected to the bus, so it returns only after the stack is running.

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
sudo systemctl restart duq-node
```
