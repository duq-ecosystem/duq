## ADDED Requirements

### Requirement: owner-identity is built of these packages
The capability SHALL be built of `internal/identity`, the port, which imports the standard library only;
`internal/identity/postgres`, its adapter, which imports the standard library, the port and
`github.com/jackc/pgx/v5`, and is imported only by `cmd/duq` and `test/integration`; `internal/pairing`, the
pairing of the owner, which imports the standard library, `internal/channel` and the port, and is imported only by
`cmd/duq`; and `internal/identity/identitytest`, imported by tests only.

#### Scenario: Pipeline: A channel adapter cannot import the identity
- **WHEN** the linter checks a file of a channel adapter that imports `internal/identity`
- **THEN** it fails

### Requirement: The port identity
`identity.Identity` SHALL have `Resolve`, the user of an account in a channel and whether there is one; `Owner`,
the owner, its accounts ordered by channel, and whether there is an owner; and `PairOwner`, which makes the person
of an account the owner. A `User` SHALL hold its identifier and whether it is the owner; an `Account` its channel,
its identifier in the channel and its address.

#### Scenario: Pipeline: The owner is returned with the accounts of every channel
- **GIVEN** an identity whose owner was paired in two channels
- **WHEN** the owner is asked
- **THEN** it is returned with both accounts, ordered by the channel's name

### Requirement: The owner is made in one transaction
`PairOwner` of `internal/identity/postgres` SHALL, in one transaction, lock the owner's row or insert the owner when
there is none, delete the owner's other accounts of the account's channel, and insert the account or give an
existing row of that channel and identifier the address and the owner. A second owner SHALL be refused by the
index `users_one_owner`, not by the code.

#### Scenario: Pipeline: Pairing in another channel makes no second owner
- **GIVEN** an owner paired in one channel
- **WHEN** the owner is paired in another channel
- **THEN** the identity holds one user, the owner, with an account in each channel

### Requirement: The pairing of the owner is three functions
`internal/pairing` SHALL offer `Code`, a new code; `Owner`, which waits for the person who sends the code in a
channel and makes that person the owner through the identity's `PairOwner` (`Owners`); and `OwnerByIdentifier`,
which makes the person of an identifier in a channel the owner, the identifier also being the account's address. `cmd/duq` SHALL hold the flags and the screen only.

#### Scenario: Pipeline: The person of an identifier becomes the owner with the identifier as the address
- **GIVEN** an identity without an owner
- **WHEN** `OwnerByIdentifier` is called with the channel `c` and the identifier `42`
- **THEN** the owner's one account is in `c`, with the identifier `42` and the address `42`

### Requirement: What owner-identity stores
The capability SHALL store the people in the table `users`, whose `id` is Duq's own identifier of a person and
whose partial unique index admits one owner, and how a person is known in a channel in the table
`channel_accounts`, keyed by the channel and the platform's identifier. Who the owner is SHALL be kept nowhere
else: no variable names a person. The capability keeps no secret.

#### Scenario: Pipeline: The migrations create the tables of the people
- **WHEN** the migrations are applied to an empty database
- **THEN** the database holds what these statements of `internal/migrations/0001_schema.sql` declare:

```sql
CREATE TABLE users (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    owner      boolean     NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_one_owner ON users ((true)) WHERE owner;

CREATE TABLE channel_accounts (
    channel     text        NOT NULL,
    external_id text        NOT NULL,
    address     text        NOT NULL,
    user_id     uuid        NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (channel, external_id)
);
```

### Requirement: The configuration and the libraries of owner-identity
The packages of the capability SHALL read no variable: `cmd/duq` reads `DUQ_DEFAULT_CHANNEL`, the registered
channel adapter the owner is paired in, and `DUQ_POSTGRES_DSN`. Every statement SHALL go through
`github.com/jackc/pgx/v5` (`pgx.BeginFunc`, `pgx.CollectRows`); the identifier of a user is made by `uuidv7()` of
Postgres 18; a pairing code is five bytes of `crypto/rand` written by `encoding/base32` in an alphabet without look-alikes.

#### Scenario: Pipeline: A channel nobody registered cannot pair
- **GIVEN** `DUQ_DEFAULT_CHANNEL=nobody`
- **WHEN** `duq pair` is called through the program's function
- **THEN** it returns 1 and standard error is one line that starts with
  `duq: DUQ_DEFAULT_CHANNEL: no channel adapter named "nobody"`
