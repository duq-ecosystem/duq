## Context

The Telegram adapter compared every sender with `DUQ_TELEGRAM_OWNER_ID` and named the owner's address through
`Channel.Owner()`; the installer wrote that variable from the first private sender to the bot. The core keeps all its
state in Postgres (A-6) and runs one conversation of one owner (A-1).

## Decisions

### D-1. Tables

Migration `0004_users.sql` (goose, like the others) creates `users` and `channel_accounts` as the proposal states,
and the unique partial index `users_one_owner ON users ((true)) WHERE owner`: every owner row has the same indexed
value, so a second one violates the index. `uuidv7()` is built into Postgres 18; the image of `compose.yaml` is
`postgres:18.7`.

### D-2. The identity port

`internal/identity` declares `User{ID string, Owner bool}`, `Account{Channel, ExternalID, Address string}` and the
interface `Identity`:

- `Resolve(ctx, channel, externalID) (User, bool, error)`: the user of the account, and whether there is one.
- `Owner(ctx) (User, []Account, bool, error)`: the owner, its accounts ordered by channel, and whether there is one.
- `PairOwner(ctx, Account) (User, error)`: in one transaction, it takes the owner row `FOR UPDATE`; without one it
  inserts a user with `owner = true`; it deletes the owner's accounts of the same channel with another external
  identifier; it inserts the account, or, when `(channel, external_id)` exists, sets its address and its user to the
  owner (`ON CONFLICT ... DO UPDATE`). Two concurrent first pairings cannot both create an owner: the second insert
  violates `users_one_owner` and its transaction fails.

`internal/identity/postgres` implements it with `pgx`, in the shape of `internal/credentials/postgres`. A user's
identifier is scanned as text.

### D-3. The channel port

`Channel.Owner()` is removed. `Inbound` gains `Sender`, the platform's identifier of who sent the message. A new
interface of the port, `Pairing` (A-4: a capability that needs more adds an interface), has two methods:

- `Link(ctx, code) (string, error)`: the address a person opens to send the code to Duq.
- `Paired(ctx, code) (Peer, error)`: waits for the first private message that carries the code and returns its sender
  as `Peer{ExternalID, Address, Name}`.

The Telegram adapter implements both. `Link` asks `getMe` for the bot's username and returns
`https://t.me/<username>?start=<code>`. `Paired` long-polls `getUpdates` with `DUQ_TELEGRAM_POLL_TIMEOUT`, as the
removed `FirstSender` did: a private message whose text is `/start <code>` (what Telegram sends when Start is pressed
on that link) or exactly `<code>` is the paired one; it confirms that update by one more `getUpdates` with the next
offset and returns the sender's identifier, the chat's identifier as the address and the sender's first name. Every
other update, private or not, is confirmed by the offset of the next call and ignored. A failed call ends `Paired`
with its error. `Receive` no longer compares the sender with an owner: it still drops every update that is not a
message in a private chat, sends `Only text messages are supported.` for a private message without text, and hands
every private text to `accept` with `Sender` set to the sender's identifier. The adapter's `Config.Owner` and the
core's `DUQ_TELEGRAM_OWNER_ID` are removed.

### D-4. The pairing code

`duq pair` makes the code from 8 bytes of `crypto/rand`: each byte modulo 32 indexes the alphabet
`ABCDEFGHJKLMNPQRSTUVWXYZ23456789` (32 characters; 256 is a multiple of 32, so every character is equally likely).
The code is a local variable of the command: it is not stored, logged or sent anywhere but in the printed link.

### D-5. The command `duq pair`

- Without flags: it reads `DUQ_POSTGRES_DSN`, `DUQ_TELEGRAM_BOT_TOKEN`, `DUQ_TELEGRAM_API_URL` and
  `DUQ_TELEGRAM_POLL_TIMEOUT`, opens the database and applies the migrations as `duq login` does, builds the Telegram
  adapter, makes the code, prints `Open <link> and press Start.`, waits with `Paired`, calls `PairOwner` with the
  account `{channel name, Peer.ExternalID, Peer.Address}` and prints `Owner: <Peer.Name>`.
- `--external-id <id>`: the same configuration; it asks nobody and calls `PairOwner` with
  `{channel name, id, id}` (a Telegram private chat has the identifier of its user), then prints `Owner: <id>`.
- `--status`: reads `DUQ_POSTGRES_DSN` only, opens and migrates the database, and exits with 0 when an owner exists,
  with 1 and no output when none exists, and with 2 and `duq: <error>` when it cannot tell, as `duq login --status`.
- The command without `--status` runs under `untilInterrupted`, as `install` and `login`: after `SIGINT` or `SIGTERM`
  it ends with 130 and `duq: interrupted`.

### D-6. The installer

The installer writes `compose.yaml` and `.env` as before; `.env.example` no longer has `DUQ_TELEGRAM_OWNER_ID`, so the
new `.env` does not hold it. Then, before the sign-in, it runs the owner step in the core's container with the same
`docker compose run --rm` (plus `-T` when its input is not a terminal) the sign-in uses:

1. `duq pair --status`. Exit 0: the step ends without output. Exit 1: go on. Any other status: the installer fails,
   after the output of the status.
2. When the existing `.env` (read before it was replaced) holds `DUQ_TELEGRAM_OWNER_ID` with a value other than empty
   and `0`, it runs `duq pair --external-id <value>`; otherwise `duq pair`. A non-zero exit fails the installer.

The pairing runs in the core's container, so it needs the complete `.env`: Docker Compose interpolates every
`${...:?}` of `compose.yaml`, including `DUQ_ENGINE` and `DUQ_ENGINE_RUNTIME`, and mounts the runtime's executable,
which does not exist before the engine is chosen and its runtime installed. The owner step therefore follows the
engine question and precedes the sign-in. On a clean machine the dialogue is: the bot token, the engine, the runtime's
installation, the link and `Owner: <name>`, the engine's sign-in, the start.

### D-7. The core

- `agent.New` takes the identity port. `Start` first asks `Owner`; without an owner it fails with
  `no owner is paired; run the install command on the server`, which the core prints as `duq: <error>` and exits with
  1. The greeting of a channel goes to the address of the owner's account of that channel; a channel the owner has no
  account in fails the start with `the owner has no account in <channel>`. The `owner.greeted` rule is unchanged.
- The receiver resolves every inbound message with `Resolve(channel name, Inbound.Sender)` before the inbox. The owner:
  the message is put into the inbox with `user` set to the owner's identifier, exactly as before otherwise. Anybody
  else, known or not: the channel sends `This is a private assistant. It does not talk to strangers.` to
  `Inbound.Address`, and the receiver returns nil, so the message is confirmed; nothing enters the inbox or the
  journal. A failed `Resolve` or a failed send of that reply is an error of `accept`: the message is not confirmed and
  the core stops, as for the reply to a message without text.
- `inbox.Input` and `duq.inbox.v1.Input` gain `user` (field 5); the consumer writes it into the data of
  `input.received` as `"user"`.

### D-8. Deployment onto an installation with `DUQ_TELEGRAM_OWNER_ID`

The pipeline runs `deploy/deploy.sh <hash>` on the server, with no terminal. It sources the existing `.env` and runs
`DUQ_IMAGE=<image>:<hash> DUQ_DIR=$PWD sh ./install.sh </dev/null`. `install.sh` pulls the image, copies the new `duq`
out of it and, its input being `/dev/null` and `/dev/tty` unavailable, runs `duq install --dir <dir>` with input
`/dev/null`. The installer:

1. writes `compose.yaml` and `.env`: every variable is in the existing `.env` or the environment, so nothing is asked;
   `DUQ_IMAGE` is the new image; `DUQ_TELEGRAM_OWNER_ID` is not written;
2. runs `docker compose run --rm -T duq pair --status` in the new image: Compose starts nothing new (the database and
   the bus are running), the command applies `0004_users.sql`, finds no owner and exits with 1;
3. reads `DUQ_TELEGRAM_OWNER_ID=<id>` from the existing `.env` it kept in memory and runs
   `docker compose run --rm -T duq pair --external-id <id>`, which needs no terminal and no Telegram call: it stores
   the owner with the Telegram account `<id>` whose address is `<id>`, and prints `Owner: <id>`;
4. runs `duq login --status`, which answers 0 for the signed-in engine, so no sign-in runs;
5. runs `docker compose up -d --wait`: the core is recreated with the new image, finds the owner, finds
   `owner.greeted` of `telegram` in the journal and sends nothing, and becomes healthy; then the node is installed and
   `Duq is installed.` is printed.

`deploy.sh` then finds the new revision at `/health` and at `/nodes/<node>`. No step reads the terminal, so the
deployment succeeds without one. The old core keeps running until step 5 and never reads the new tables. The next
deployment finds no `DUQ_TELEGRAM_OWNER_ID` and an owner: step 2 exits with 0 and step 3 does not run.

## Risks / Trade-offs

- `duq pair` and a running core both long-poll the same bot; Telegram answers the second poller with a conflict.
  The installer pairs only when there is no owner, which on a clean machine is before the core first starts.
- A stranger's message without text gets `Only text messages are supported.`: the adapter answers it before the
  sender is resolved, as D-3 keeps that reply in the adapter.
- An input published to `duq.inbox` by hand without `user` is recorded with an empty `user`.
