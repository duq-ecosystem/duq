## Why

Duq knows its owner by a number in `.env`: `DUQ_TELEGRAM_OWNER_ID`, the Telegram identifier of the owner, which the
Telegram adapter compares with every sender. A platform's identifier is the key of the person, the channel adapter
decides who is served, and a second channel would need a second such number. The owner is a person; how that person
is known in a channel is a fact about the person, kept in the database with the rest of Duq's state.

## What Changes

- The database holds people and their accounts in channels. One person is the owner; the database itself guarantees
  that there is at most one.
- A new command `duq pair` pairs the owner: it prints a link with a one-time code, waits for the first private message
  that carries the code, and makes its sender the owner. `duq pair --status` tells whether an owner exists;
  `duq pair --external-id <id>` pairs the owner by a known identifier without asking anybody.
- The installer's owner step runs `duq pair` in the core's container, the way the sign-in runs `duq login`. It is
  skipped when an owner exists. An installation whose `.env` names `DUQ_TELEGRAM_OWNER_ID` is upgraded by
  `duq pair --external-id` with that value, without a dialogue.
- `DUQ_TELEGRAM_OWNER_ID` is removed from `.env.example`, `compose.yaml`, the core's configuration and the Telegram
  adapter. **BREAKING** for a configuration that sets it outside the installer: the variable is no longer read.
- The core does not start without an owner. It greets the owner at the address of the owner's account in each
  channel. It resolves the sender of every inbound message before the message enters the inbox: a message of the owner
  is served as before and its `input.received` names the owner; anybody else gets
  `This is a private assistant. It does not talk to strangers.` and nothing is stored.
- The channel port loses `Owner()`; an inbound message names its sender; a new interface of the port gives the link
  for a code and waits for the message that carries it.

## Capabilities

### New Capabilities
- `owner-identity`: people and their accounts in channels, the one owner, pairing by a code, re-pairing, the owner of
  an input.

### Modified Capabilities
- `install`: the owner step pairs the owner by a link with a code and is skipped when an owner exists; the upgrade
  from `DUQ_TELEGRAM_OWNER_ID`; the greeting goes to the owner's account; a core without an owner does not start; the
  requirement that every channel adapter names its owner is removed.
- `telegram-text-turn`: the core reads three `DUQ_TELEGRAM_*` variables; who is served is decided by identity; a
  stranger gets a fixed reply.

## What is stored

Migration `0004_users.sql` adds two tables.

- `users (id uuid PRIMARY KEY DEFAULT uuidv7(), owner boolean NOT NULL, created_at timestamptz NOT NULL DEFAULT now())`
  with the unique partial index `users_one_owner ON users ((true)) WHERE owner`. A row is a person Duq knows. The
  table exists so that a person has a key of Duq's own, independent of any platform; the index makes a second owner
  impossible whatever the code does (A-1). The identifier is a UUID version 7 made by Postgres 18's `uuidv7()`.
- `channel_accounts (channel text NOT NULL, external_id text NOT NULL, address text NOT NULL, user_id uuid NOT NULL
  REFERENCES users (id), created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (channel, external_id))`. A row is
  how a person is known in a channel (the platform's identifier of the sender) and where an answer to that person goes.
  The table exists so that the platform's identifier is a key of an account, never of a person, and so that the core
  finds the owner's address in every channel without configuration.

The journal gains one field: the data of `input.received` names the user, `"user": "<uuid>"`. The inbox message
`duq.inbox.v1.Input` gains the field `user`, which carries it from the receiver to the journal.

## What is deliberately absent

- Roles, permissions and any user other than the owner.
- Invitations, and a table of pending pairing codes: the code lives only in the process of `duq pair`.
- Any record of strangers: neither their messages nor their identifiers are stored or logged.
- Names of people: the name of the paired sender is printed once and not stored.
- A way to remove the owner or to have no owner after one was paired.

## Impact

- New packages: `internal/identity` (port), `internal/identity/postgres` (adapter). Migration `0004_users.sql`.
- `internal/channel` (port), `internal/channel/telegram`, `internal/agent`, `internal/inbox`, `internal/inbox/jetstream`,
  `proto/duq/inbox/v1/input.proto`, `internal/install`, `cmd/duq` (new command `pair`; core configuration).
- `.env.example`, `compose.yaml`, `.golangci.yaml`, `AGENTS.md`, `README.md`, `docs/architecture.md`,
  `docs/capabilities.md`.
- No new dependency: `pgx`, `telego`, `crypto/rand` are in use. No new process. No timer, retry, limit or cache.
