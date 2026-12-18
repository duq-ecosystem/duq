## Context

`cmd/duq/core.go` builds the default channel, the engine and the agent in one process; `internal/agent/agent.go` holds
`accept` (the owner check) and `receive`; `cmd/duq/pair.go` pairs the owner; the Telegram adapter reads its token from
`DUQ_TELEGRAM_BOT_TOKEN`. Seven projects of the same kind were compared from their own documentation: most keep the
gateway and the agent in one process with keys in plain files; the two strict ones (IronClaw, NanoClaw) keep keys
outside the agent, and IronClaw seals them with an AEAD under a master key. The owner chose the strict form.

## Goals / Non-Goals

**Goals:** a gateway process that owns the channel and every secret; a core without a channel's key; the same
behaviour in Telegram.

**Non-Goals:** the model call through the gateway (`engine-isolation`), the node's connection (`node-link`), a second
channel, access from the internet.

## Decisions

### D-1. The gateway is a program of its own in the same image

`cmd/duq-gateway` is a composition root beside `cmd/duq` and `cmd/duq-node`. `Dockerfile` builds it into
`/usr/local/bin/duq-gateway`. The service `gateway` of `deploy/compose.yaml` runs it from the same image
(`entrypoint: ["duq-gateway"]`), with `depends_on` Postgres and NATS healthy; the service `duq` gains `depends_on`
`gateway` healthy. Its commands: no argument (run), `healthcheck`, `pair`, `credential`; an unknown argument is
rejected as `foundation` states for every program, with the prefix `duq-gateway: `.

Rejected: a subcommand `duq gateway` of the one binary. The core's binary would link the channel adapters and the
sealing, and the import rules of `A-3` could not keep them apart.

### D-2. Configuration of the gateway

Read from the environment at start, each required: `DUQ_GATEWAY_HTTP_ADDR` (compose sets `:8081`),
`DUQ_POSTGRES_DSN`, `DUQ_NATS_URL`, `DUQ_DEFAULT_CHANNEL`, `DUQ_GATEWAY_STORE_KEY`, and the variables of the default
channel's adapter (for `telegram`: `DUQ_TELEGRAM_API_URL`, `DUQ_TELEGRAM_POLL_TIMEOUT` and the four
`DUQ_TELEGRAM_DRAFTS_*`). A missing or invalid one ends the program with `duq-gateway: <error>` naming the variable
and the exit code 1. `DUQ_GATEWAY_STORE_KEY` is valid when it is exactly 64 hexadecimal digits. The compose service
`duq` no longer receives any `DUQ_TELEGRAM_*`; it keeps `DUQ_DEFAULT_CHANNEL`.

### D-3. The store of secrets

`internal/secrets` declares the port:

```go
var ErrNotFound = errors.New("no such secret")

type Store interface {
	Get(ctx context.Context, name string) (string, error) // ErrNotFound when absent
	Put(ctx context.Context, name, value string) error    // replaces
	Delete(ctx context.Context, name string) error        // no error when absent
}
```

`internal/secrets/postgres` implements it on the table `secrets`. A value is sealed with
`golang.org/x/crypto/chacha20poly1305` (`NewX`): `sealed` is a fresh random 24-byte nonce followed by the ciphertext,
and the additional data is the row's `name`, so a sealed value moved to another row does not open. A row that does not
open fails `Get` with an error that names `DUQ_GATEWAY_STORE_KEY`. Names are `<kind>/<name>`; this change uses
`channel/<adapter name>`.

Rejected: pgcrypto (the key would travel to Postgres in every statement and appear in its logs); a file per secret
(state outside Postgres, `A-6`); storing in plain text as most projects of the kind do (a dump or a backup of the
database would hold every key).

### D-4. The channel adapter is given its credential

`channel.Adapter.New` becomes `New(log *slog.Logger, credential string) (Channel, error)`. The gateway reads
`channel/<DUQ_DEFAULT_CHANNEL>` from the store and passes it. When the row is absent the gateway ends with
`duq-gateway: the channel <name> has no credential; run the install command on the server`. The Telegram adapter's
configuration loses `Token`; `Install.Credential.Variable` stays as the name under which the installer finds an answer
in its environment.

### D-5. The owner check and the inbox move to the gateway

`internal/gateway` holds the application of the gateway. `accept` and `receive` move there from `internal/agent`
unchanged in behaviour: resolve the sender (`identity.Resolve`); a stranger is sent the stranger's reply; the owner's
`channel.Start` is confirmed and nothing else; any other message of the owner is put into the inbox (`inbox.Put`) with
the origin `channel:<id>`. The inbox stays the one way a turn starts (`A-7`); no new bus message carries an inbound
message.

### D-6. The core reaches the channel over the bus

`proto/duq/channel/v1/channel.proto` declares `SendRequest{address, text}`, `SendResponse{}`,
`DraftRequest{address, id, text, thinking}` and `DraftResponse{later}`. `internal/bus` names the subjects
`duq.channel.<name>.send` and `duq.channel.<name>.draft`. The gateway answers them from its channel (`bus.Respond`); a
failed send or draft is answered with `Duq-Error` (`A-16`); `channel.ErrDraftLater` is not a failure and is answered
with `later` true. `internal/channel/bus` implements for the core what the agent needs of a channel, `Send` and
`channel.Drafts`, by `bus.Request`; it returns `channel.ErrDraftLater` for `later`. The agent takes that narrower
interface instead of `channel.Channel`. The requests have no timeout of their own, as every bus request of the core;
a gateway that is down fails the request with the bus's "no responders" error, and the core stops with that error,
as an unsent answer stops it today (fail fast); the input stays in the inbox and is handled when the core runs again.

Rejected: gRPC for these two calls. They are plain request and reply, which the bus already carries.

### D-7. Migrations are applied by the gateway

`migrations.Up` is called by the gateway at start and by its commands `pair` and `credential`, before anything else
touches the database. The core calls it no more; compose starts the core after the gateway is healthy.
`0007_secrets.sql` creates `secrets`.

### D-8. Health of the gateway

`GET /health` on `DUQ_GATEWAY_HTTP_ADDR` answers as the core's does: `{"version","postgres","nats"}`, 200 when both
are true. The port is not published. `duq-gateway healthcheck` requests it and is the compose health check, with the
core's intervals. Before it listens the gateway has applied the migrations, opened the credential and asked the
platform to accept it (`Channel.Check`).

### D-9. The commands `pair` and `credential`

`duq-gateway pair`, `pair --status` and `pair --external-id` are `cmd/duq/pair.go` moved, reading the credential from
the store. `duq-gateway credential --status` exits with 0 when the row of the default channel exists and the adapter's
check of a credential accepts its value, 1 with no output when there is no row or the check refuses the value, 2 with
one line `duq-gateway: <error>` when it cannot tell. A credential the platform revoked is therefore asked again by
the install command. `duq-gateway credential` reads standard
input to its end, cuts one trailing line break, refuses an empty value, and puts it into the store; it prints nothing.

### D-10. The installer

After it has written `.env` (generating `DUQ_GATEWAY_STORE_KEY` when the existing `.env` has none, by the function
that generates the database password, 32 random bytes), the installer runs, in the step `Database and bus`,
`docker compose run --rm -T gateway credential --status`. On 1 it finds the credential, in this order: the value of
the adapter's variable in the installer's environment; the adapter's question, checked by the adapter's check as
today. It hands the value to `docker compose run --rm -T gateway credential` on
standard input. Then it pairs the owner with `gateway pair` as it did with `duq pair`. The credential's question
therefore comes after the engine's questions and before the pairing. `.env` is written from `.env.example`, which no
longer has the variable, so an upgraded `.env` loses the line (`The installer writes the configuration`).

### D-11. Import rules

`.golangci.yaml` (`depguard`): `internal/channel/registry` stays the only importer of a channel adapter and is
imported by `cmd/duq-gateway` and `internal/install` only; `internal/secrets/postgres` is imported by
`cmd/duq-gateway` only; `cmd/duq` imports neither.

## Risks / Trade-offs

- [The key in `.env` and the sealed rows are on one server] → the sealing protects a dump, a backup and a reader of
  the database without the file; a reader of the host's root files has both. Accepted by the owner.
- [A lost `DUQ_GATEWAY_STORE_KEY`] → the rows do not open and the gateway does not start; the owner runs the install
  command, which asks for the credential again after `secrets` is emptied by hand. No recovery mechanism is added.
- [The core and the gateway restart apart] → a core whose answer cannot be sent stops as today and is started again
  by Compose; the inbox keeps the input it did not finish and what the gateway accepted meanwhile.
- [The first deployment has no credential in the store] → the gateway does not start until the owner has run the
  install command on the server; the pipeline's deployment of this change is green only after that.
