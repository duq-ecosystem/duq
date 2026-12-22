## MODIFIED Requirements

### Requirement: The configuration and the libraries of owner-identity
The packages of the capability SHALL read no variable: `cmd/duq` reads `DUQ_DEFAULT_CHANNEL`, the registered
channel adapter the owner is paired in, and `DUQ_POSTGRES_DSN`. Every statement SHALL go through
`github.com/jackc/pgx/v5` (`pgx.BeginFunc`, `pgx.CollectRows`); the identifier of a user is made by `uuidv7()` of
Postgres 18; a pairing code is five bytes of `crypto/rand` written by `encoding/base32` in an alphabet without look-alikes.

#### Scenario: Pipeline: A channel nobody registered cannot pair
- **GIVEN** `DUQ_DEFAULT_CHANNEL=nobody`
- **WHEN** `duq pair` is called through the program's function
- **THEN** it returns 1 and standard error is one line that starts with
  `duq: DUQ_DEFAULT_CHANNEL: unknown channel "nobody"`
