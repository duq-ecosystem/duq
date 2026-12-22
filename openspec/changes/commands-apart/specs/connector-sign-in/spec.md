## ADDED Requirements

### Requirement: The store decides whose sign-in of a connector stands

The store's write of a link SHALL keep it only when the row holds none. A sign-in whose link was not kept SHALL
answer its request with the link the row holds, end its own exchange, and write, remove and tell nothing more.
Nothing in the core SHALL make a sign-in wait for another: a request SHALL wait for the first answer of its own
sign-in only, until its own context ends.

#### Scenario: Pipeline: A sign-in of one server does not wait for a slow one of another
- **GIVEN** a server `a` that answers 401 and then nothing, and a server `b` that answers 401 and gives its link
- **WHEN** `a` is connected and, while its request waits, `b` is connected
- **THEN** the connection of `b` is answered with the link of `b` while the request of `a` still waits

#### Scenario: Pipeline: A request for a sign-in ends with its context
- **GIVEN** the servers `a` and `b`, which answer 401 and then nothing
- **WHEN** `a` is connected, and `b` is connected in a request whose context ends before `DUQ_CONNECTORS_TIMEOUT`
  has passed on the test's clock
- **THEN** the connection of `b` returns the error of its context when that context ends

#### Scenario: Pipeline: Two sign-ins of one server begun at once give one link
- **GIVEN** a server that answers 401 and is not kept, and a hub whose answers to the waits are held back by the
  test
- **WHEN** the server is connected in two requests, both waits are held at the hub, and the test lets them go
- **THEN** both connections are answered with one URL, the store holds the connector with that link, one wait is
  left at the return, and no notice is given

### Requirement: The start limit of a sign-in bounds what is asked of the server

The time before a link, `DUQ_CONNECTORS_TIMEOUT`, SHALL be stopped when the server gave the link, before the store
is written: no call of the store SHALL run in a context that time can end, and its passing SHALL reach nobody as
`context.Canceled`. A link the server gave after that time had passed SHALL NOT be kept or given: the sign-in ends
as `its sign-in did not start in time`.

#### Scenario: Pipeline: A link given in time is kept and given whatever the store takes
- **GIVEN** a server that answers 401 and gives its link at once, and a store that keeps the link only after
  `DUQ_CONNECTORS_TIMEOUT` has passed on the test's clock, in a request that outlives it
- **WHEN** the server is connected
- **THEN** the context the store was called in had not ended, the text is
  `<title> asks for a sign-in. The owner opens: <URL>`, and the store holds the link

#### Scenario: Pipeline: A link given after the start limit is not kept
- **GIVEN** a server that answers 401 and gives its link only after `DUQ_CONNECTORS_TIMEOUT` has passed on the
  test's clock
- **WHEN** it is connected
- **THEN** the connection is answered `<title> did not sign in: its sign-in did not start in time`, the store was
  not asked to keep a link, and no connector is kept

## MODIFIED Requirements

### Requirement: A sign-in that began is kept by the store of connectors

Before it gives a link, the core SHALL keep it in the row of its connector, and SHALL first keep a connector that
was not kept. A write that fails SHALL end the sign-in as the error of the request that began it: no link, no
notice. A request for a sign-in while the store holds a link SHALL be answered with that link; sign-ins begin
beside each other, and the store decides whose stands.

#### Scenario: Pipeline: A sign-in that began is kept when its link is given
- **GIVEN** a server that answers 401 and is not kept, and a hub whose answer to the wait is held back by the test
- **WHEN** the server is connected
- **THEN** no connector is kept while the answer is held, and once the link is given the store holds the connector,
  not connected, with the link of its sign-in

#### Scenario: Pipeline: A store that cannot keep that a sign-in began gives no link
- **GIVEN** a server that answers 401 and is not kept, and a store of connectors whose writes fail
- **WHEN** the server is connected
- **THEN** the connection returns the store's error and no link, no notice is given, no connector is kept, and the
  wait at the return has ended

### Requirement: The sign-ins under way are held by the manager alone

`manager.SignIns` SHALL hold, by connector, each wait under way in this process with what ends it, and no entry of
a wait that ended: no link, no outcome. A removal SHALL end every wait of its connector; the beginning of a
sign-in SHALL end none. The manager SHALL hold the hub's address, the two times of a sign-in, its return
(`connectors.Return`) and the function of a notice, given to `manager.New`, and SHALL offer `Start`, called once
before the core serves.

#### Scenario: Pipeline: A removed connector ends its wait
- **GIVEN** a sign-in under way for the connector `srv`, waiting at a return in memory for the `state` `s1`
- **WHEN** `srv` is removed
- **THEN** the wait for `s1` has ended, and handing `s1` an authorization reports it unknown

#### Scenario: Pipeline: An ended wait and a removal leave no entry
- **GIVEN** a manager on sign-ins built for the test
- **WHEN** a sign-in of `srv` ends by the server's refusal, and a connector that never signed in is removed
- **THEN** the sign-ins hold no entry
