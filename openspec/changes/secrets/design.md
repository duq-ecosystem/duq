## Context

`cmd/duq/core.go` builds the default channel from `DUQ_TELEGRAM_BOT_TOKEN` and the engine with
`internal/credentials/postgres`, which keeps the engine's key in the plain table `credentials`. `cmd/duq/pair.go`
builds the same channel to pair the owner. The installer writes the token into `.env`.

## Goals / Non-Goals

**Goals:** one sealed place for every key of Duq; no key in `.env`, in a container's environment or in a readable
column; the same behaviour in Telegram.

**Non-Goals:** a process of its own for the keys; the vendor's runtime (`engine-isolation`); the node's key
(`node-link`).

## Decisions

### D-1. The store of secrets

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
and the additional data is the row's `name`, so a sealed value moved to another row does not open. A row that does
not open fails `Get` with an error that names `DUQ_STORE_KEY`. Names are `<kind>/<name>`.
`internal/secrets/secretstest` holds the in-memory store and the port's contract suite (`test-pyramid`, D-3).

Rejected: pgcrypto (the key would travel to Postgres in every statement and appear in its logs); a file per secret
(state outside Postgres, `A-6`); plain text (a dump or a backup would hold every key).

### D-2. The key of the store

`DUQ_STORE_KEY` is read by the core and by every command that opens the store; it is valid when it is exactly 64
hexadecimal digits. `deploy/.env.example` lists it; the installer generates it when the existing `.env` has none, by
the function that generates the database password, and keeps an existing one.

### D-3. The schema

The six migrations are replaced by one, `0001_schema.sql`, that creates the schema as it stands after them, with the
table `secrets` and without the table `credentials`. The owner decided that an existing database is not carried
over: it holds nothing of value, and the installation is made anew on an empty database. goose stays the tool that
applies the schema at start.

### D-4. The channel adapter is given its credential

`channel.Adapter.New` becomes `New(log *slog.Logger, credential string) (Channel, error)`. The core and `duq pair`
read `channel/<DUQ_DEFAULT_CHANNEL>` from the store and pass it; an absent row ends the program with
`duq: the channel <name> has no credential; run the install command on the server`. The Telegram adapter's
configuration loses `Token`; `Install.Credential.Variable` stays as the name under which the installer finds an
answer in its environment.

### D-5. The command `credential`

`duq credential` reads standard input to its end, cuts one trailing line break, refuses an empty value, and puts it
into the store under `channel/<DUQ_DEFAULT_CHANNEL>`; it prints nothing. `duq credential --status` exits with 0 when
the row exists and the adapter's check of a credential accepts its value, 1 with no output when there is no row or
the check refuses it, 2 with one line `duq: <error>` when it cannot tell. Both apply the schema first, as
`duq pair` does.

### D-6. The engine's credentials

The core's `engine.Credentials` is the store under the one name `engine/<DUQ_ENGINE>`: `Load` is `Get` with
`ErrNotFound` as nothing kept, `Save` is `Put`, `Remove` is `Delete`. `internal/credentials/postgres` is removed.
`duq login` and the adapters are unchanged.

### D-7. The installer

After it has written `.env`, in the step `Database and bus`, the installer runs
`docker compose run --rm -T duq credential --status`. On 1 it takes the credential from the adapter's variable in its
own environment, or else asks the adapter's question and checks the answer with the adapter's check as today, and
hands the value to `docker compose run --rm -T duq credential` on standard input. Then it pairs the owner as before.
The credential's question therefore comes after the engine's questions and before the pairing. The styled
dialogue's requirement of `install` is modified to this order: the installer can tell whether a credential is kept
only once the database runs, and the token is asked next to the pairing that needs it. `.env` is written
from `.env.example`, which no longer has the token's variable.

### D-8. Import rules

`.golangci.yaml` (`depguard`): `internal/secrets/postgres` is imported by `cmd/duq` only; `internal/secrets/secretstest`
by test files only.

## Risks / Trade-offs

- [The key in `.env` and the sealed rows are on one server, and the core holds both in its memory] → the sealing
  protects a dump, a backup and a reader of the database without the file; a reader of the host's root files has
  both. Accepted by the owner: no foreign code runs in the core's process.
- [A lost `DUQ_STORE_KEY`] → the rows do not open and the core does not start; the owner empties `secrets` and runs
  the install command, which asks again. No recovery mechanism is added.
- [The first deployment has no credential in the store] → the core does not start until the owner has run the
  install command on the server; the pipeline's deployment of this change is green only after that.
