## MODIFIED Requirements

### Requirement: The model is given a server's tools as they were kept

Every engine SHALL reach through `tools_call`, behind the approval gate, every tool of the connected servers that
is not `off`, named `<connector>_<tool>`, with the description and the schema kept at the connection. A tool in the
state `asks` SHALL run only after the owner's confirmation; a `free` one SHALL run at once. A call SHALL reach the
server under the tool's own name, with the values the owner gave and every required header declared with a constant
value, as the connection does.

#### Scenario: A free tool answers a question
- **GIVEN** `context7` connected on production and its tools `free`
- **WHEN** the owner asks Duq for the documentation of a library
- **THEN** the model's reply in the journal holds a call of `tools_call` that names a tool `context7_…` and its
  result, and the owner is shown no card

#### Scenario: A tool that asks waits for the owner
- **GIVEN** a tool of `context7` in the state `asks`
- **WHEN** the model calls it
- **THEN** the owner receives the approval card of that call, and the tool runs only after `Approve`

#### Scenario: Pipeline: The list holds what is kept, without the tools that are off
- **GIVEN** the connectors `b` with the tools `x` (`free`) and `y` (`off`), and `a` with the tool `z.1` (`asks`)
- **WHEN** the provider of the connectors lists its tools
- **THEN** after the six managing tools the list is `a_z_1` with consequences and `b_x` without, in that order,
  with their kept descriptions, each deferred, of the groups `a` and `b`

#### Scenario: Pipeline: A call goes to the server under the tool's own name
- **GIVEN** the connector `a` with the tool `z.1` and the kept value `k` of its header `X-Key`
- **WHEN** `a_z_1` is called with the arguments `{"q":1}`
- **THEN** the server of `a` is called with the tool `z.1`, those arguments and the header `X-Key: k`

#### Scenario: Pipeline: A constant required header is sent as declared
- **GIVEN** a server whose required header `X-Version` declares the value `2` and that declares no other header
- **WHEN** it is connected, and one of its tools is called
- **THEN** the owner is asked for no key, and the server receives `X-Version: 2` when its tools are read and when
  the tool is called
