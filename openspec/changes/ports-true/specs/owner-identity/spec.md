## MODIFIED Requirements

### Requirement: The pairing of the owner is two functions
`internal/pairing` SHALL offer `Code`, a new code, and `Owner`, which waits for the person who sends the code in a
channel and makes that person the owner through `PairOwner` of the `identity.Identity` it is given. It SHALL
declare no interface of its own, and SHALL import none of `net`, `net/http`, `os`, `os/exec`, `database/sql` and
`syscall`. `cmd/duq` SHALL hold the flags and the screen only.

#### Scenario: Pipeline: The person who sends the code becomes the owner
- **GIVEN** an identity in memory without an owner, and a channel in memory in which `Ann` sends the code
- **WHEN** `Owner` is called with that code
- **THEN** it returns `Ann`, and the identity holds one owner, whose one account is `Ann`'s in that channel
