## MODIFIED Requirements

### Requirement: The port connectors.Store

`connectors.Store` SHALL keep the connectors by five methods. `Add` keeps a connector, not connected and without a
sign-in, and changes nothing when its name is kept. `Get` returns one, `List` all by name, `Remove` deletes one
with its tools. `SetSignIn` keeps a link only when the connector holds none, or, empty, that there is none, and
returns the link then held. The three return `ErrNotFound` for an absent name. `Connected` and `SignIn` SHALL be
set by the store alone.

#### Scenario: Pipeline: The store of connectors keeps its contract in memory
- **WHEN** the contract suite of `connectorstest` runs against the store in memory
- **THEN** every case passes: a connector added is read back not connected, a taken name keeps the first connector
  as it was, the list is by name, a removed connector and its tools are `ErrNotFound`, a connector added with a link is kept
  without it, a link set is returned and listed until it is set to none, a second link set while one is held
  returns the first and leaves it held, and a link set for an absent connector is `ErrNotFound`
