## Decisions

- **D-1 The health check asks over TCP.** `pg_isready -h 127.0.0.1 -U duq -d duq` in the container of `postgres`.
  The image's entrypoint starts the server of its initialisation with `listen_addresses=''`, so nothing answers on
  `127.0.0.1:5432` until the server the core reaches listens on every address. The loopback address of the container
  is enough: the server listens on `*`, and the check does not depend on the name of the service.

- **D-2 The proof is the stack's test repeated.** `deploy/compose.yaml` is not read by a test (`AGENTS.md`); what it
  does is shown by `test/compose`, whose installer tests start a fresh volume each, and by the measurement of the
  proposal.
