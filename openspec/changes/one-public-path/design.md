## Context

`internal/install/public.go` asks the address and then `Does Duq serve this address itself?`, keeps the answer as
`DUQ_PUBLIC_EDGE`, and `config.profiles` adds the profile `edge` only for `true`. `deploy/compose.yaml` publishes the
core's public port on `127.0.0.1:${DUQ_PUBLIC_PORT}` for the other way. The installer starts the stack with
`docker compose up -d --wait` and so already waits for every service's health check.

## Goals / Non-Goals

**Goals:** one way; a taken port and an address that does not answer are told by the installer, at once.

**Non-Goals:** see the proposal.

## Decisions

### D-1. One way

`publicURL` asks the address only. `keyPublicEdge`, `publicEdge`, the second question, the printed line and
`DUQ_PUBLIC_PORT` are deleted. `config.profiles` adds `edge` exactly when `DUQ_PUBLIC_URL` is not empty. The core's
public port is no longer published; `edge` reaches it as `duq:8081` on the stack's network.

### D-2. The ports

When the configuration has an address and `docker compose ps` of the installation shows no running `edge`, the
installer opens a listener on `:80` and on `:443` and closes it. A port that cannot be listened on stops the
installer with `Duq serves <address> itself and needs the ports 80 and 443 free; port <n> is taken.`. The check is
`Options.Free func(port int) error`, the real one given by `cmd/duq`.

### D-3. The address answers

The service `edge` gains the health check `wget -q -O /dev/null https://${DUQ_PUBLIC_HOST}/oauth/client.json`, with
the interval, the retries and the start period written in `compose.yaml` beside those of the other services. Caddy's
image has `wget`. The request leaves the container for the address's DNS name and comes back through the published
port, so it passes only when the record points to this machine and the certificate was issued. A health check and
the wait of `docker compose up --wait` are the tool's own mechanism for readiness.

### D-4. Tests

Unit: the profile, the one question, the taken port with `Free` of the test. `test/compose`: `docker compose config`
names `edge` with its health check and the core without a published public port. The certificate of a real name is
verified on the production installation.

## Risks / Trade-offs

- A machine that already serves a site on 443 cannot have Duq's address on it → the installer says so; that is
  the chosen meaning of "one way".
- The health check depends on the machine reaching its own public address → true of an ordinary server; where it
  is not, the installer fails with the service `edge` named unhealthy.

## Migration Plan

On production: free the ports 80 and 443, remove `DUQ_PUBLIC_EDGE` and `DUQ_PUBLIC_PORT` from `.env`, deploy. The
address `DUQ_PUBLIC_URL` is kept.
