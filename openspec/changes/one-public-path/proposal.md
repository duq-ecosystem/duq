## Why

`connector-sign-in` gave the public address two ways to be served: Duq's own Caddy, or a web server the owner
already runs, chosen by a question of the installer. The project owner rejects it: two ways are two things to
test, document and get wrong, and the production installation went the second way, so the way every new owner gets
was never run. The address of Duq is Duq's: Duq serves it itself, always.

Reading the installer also showed two holes of that change: it does not notice that the ports are taken, and it
never checks that the address answers.

## What Changes

- **BREAKING** The question `Does Duq serve this address itself?`, the variable `DUQ_PUBLIC_EDGE`, the line
  `Forward … to …` and the port `DUQ_PUBLIC_PORT` on `127.0.0.1` are removed. An installation with a public address
  runs the service `edge`; one without runs none.
- Before it starts the stack with an address whose `edge` does not run yet, the installer checks that the ports 80
  and 443 are free and stops with a sentence that names the taken port.
- The service `edge` has a health check that asks the address itself for `/oauth/client.json`, so the installer,
  which waits for the stack to be healthy, ends with an error when the address does not answer: a DNS record that
  points elsewhere, a certificate that was not issued.

## What is stored

Nothing new. `.env` loses `DUQ_PUBLIC_EDGE` and `DUQ_PUBLIC_PORT`.

## What is deliberately absent

- Any way to put Duq's public address behind another web server, a tunnel, another port or another address of the
  machine. What else wants the ports 80 and 443 of the machine moves.
- A migration of an installation that used the removed way: the one such installation is the project's own.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `install`: the requirements "The installer asks for the public address" and "Duq serves its public address,
  or the owner's web server does" are replaced by "The installer asks one question about the public address",
  "Duq serves its public address itself" and "The installer says when the address cannot be served".

## Impact

- `internal/install` (`public.go`, `config.go`), `deploy/compose.yaml`, `deploy/.env.example`, `test/compose`,
  `test/integration`.
- `docs/architecture.md`, `AGENTS.md`, `README.md`.
- The production installation: the web server that holds its ports 80 and 443 today has to leave them before this
  change is deployed.
