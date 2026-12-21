## MODIFIED Requirements

### Requirement: The model finds a server's tools by a search

While a server is connected with a tool that is not `off`, the model SHALL be given `tool_search`. It SHALL score
each such tool by the words of the query, a word in the name counting 3, and otherwise 1 when the description or
the name of an argument holds it, and return, by score and then by the order of the list, at most
`DUQ_TOOLS_SEARCH_LIMIT` records — the name, the first 500 characters of the description, the required arguments —
and `more`, the number found and not returned.

#### Scenario: Duq finds a tool of a connected server and uses it
- **GIVEN** the production installation with a server of many tools connected
- **WHEN** the owner asks Duq in Telegram for something only that server's tools can answer
- **THEN** the model's replies in the journal hold a call of `tool_search`, then a call of `tool_call` that names a
  tool of that server, and the owner receives the answer

#### Scenario: A model call no longer carries the servers' definitions
- **GIVEN** the production installation on the engine `native` with the server of 64 tools connected
- **WHEN** the owner asks the question that took 55 288 input tokens before this change
- **THEN** the usage of the turn's first model call in the journal has less than half as many input tokens

#### Scenario: Pipeline: The model is listed the tools of the core and the three tools of the discovery
- **GIVEN** a provider with the tool `core` and the deferred tools `a_x` and `b_y` of the groups `a` and `b`
- **WHEN** the tools are listed
- **THEN** the list is `core`, `tool_search`, `tool_describe`, `tool_call`

#### Scenario: Pipeline: Without a deferred tool nothing is added
- **GIVEN** a provider with the tool `core` only
- **WHEN** the tools are listed
- **THEN** the list is `core`

#### Scenario: Pipeline: A word in the name counts more than one in the description
- **GIVEN** the deferred tools `a_note` ("Writes a page"), `a_page` ("Reads it") and `b_time` ("Tells the time"),
  and the limit 5
- **WHEN** `tool_search` is called with the query `Page`
- **THEN** the result holds `a_page`, then `a_note`, each with its description and its required arguments, and
  `"more":0`

#### Scenario: Pipeline: A word matches the name of an argument
- **GIVEN** the deferred tool `a_x` ("Does it") whose schema has the property `title`, and the tool `a_y`
- **WHEN** `tool_search` is called with the query `title`
- **THEN** the result holds `a_x` only

#### Scenario: Pipeline: A search returns no more than the limit
- **GIVEN** three deferred tools whose names hold `page`, and the limit 2
- **WHEN** `tool_search` is called with the query `page`
- **THEN** the result holds the first two in the order of the list and `"more":1`

#### Scenario: Pipeline: A search that finds nothing and a query without a word say so
- **WHEN** `tool_search` is called with the query `zzz`, and with the query `?!`
- **THEN** the first result is `{"tools":[],"more":0}`, and the second is the error result
  `tool_search takes query: words of what the tool does.`

#### Scenario: Pipeline: A search cuts a long description
- **GIVEN** the deferred tool `a_x` whose description is 600 characters
- **WHEN** `tool_search` finds it
- **THEN** its record holds the first 500 characters of the description

## ADDED Requirements

### Requirement: Arguments that are not JSON run nothing

`tool_call` and `tool_describe` whose arguments are not JSON SHALL be answered with the error result
`The arguments of <tool> are not JSON: <cause>`, and SHALL neither call a tool nor return an error of the core. A
tool whose schema cannot be read is answered `the schema of <name> cannot be read: <cause>`, as
`A tool whose schema Duq cannot read is not called` requires.

#### Scenario: Pipeline: Arguments that are not JSON are named and call nothing
- **GIVEN** the deferred tool `a_x`
- **WHEN** `tool_call` is called with the arguments `{"name":`
- **THEN** the result is an error that begins with `The arguments of tool_call are not JSON: `, and `a_x` has not
  run

### Requirement: tool-discovery is built of these packages

The capability SHALL be built of `internal/discovery`, one wrapper of a `tools.Provider` that lists what is not
deferred and gives the three tools over what is. Besides the standard library it SHALL import `internal/tools` and
`internal/toolschema` only, and SHALL be imported only by `cmd/duq`, which wraps with it the gate's view of every
step. The check of a call's arguments is `internal/toolschema`'s, written once for the discovery and the
connectors' manager.

#### Scenario: Pipeline: The import rules of the discovery hold
- **WHEN** `golangci-lint run` checks the repository
- **THEN** `depguard` reports nothing: the strict list of `internal/discovery` allows `internal/tools` and
  `internal/toolschema`, and the strict list of no package but `cmd/duq` allows `internal/discovery`

### Requirement: The port tools.Provider as the discovery wraps it

`internal/discovery` SHALL declare no port: `New` takes a `tools.Provider` and its `Limits` and returns a
`*Provider`, which is a `tools.Provider`. `List` returns the error of the wrapped `List`. `Call` of a name that is not one of the three
tools SHALL be passed to the wrapped provider unchanged, and `tool_call` SHALL call the wrapped provider under the
found tool's own name; an error the wrapped provider returns is returned as it is.

#### Scenario: Pipeline: The discovery keeps the contract of a tools provider
- **GIVEN** the declarations
  ```go
  type Limits struct {
      Search  int
      Listing int
  }
  func New(inner tools.Provider, limits Limits) *Provider
  ```
- **WHEN** the contract suite of `toolstest` runs against the discovery over the provider in memory
- **THEN** every case passes

### Requirement: What tool-discovery stores

The capability SHALL store nothing: no table, no secret and nothing in memory between two calls. Every list and
every search is made from what the wrapped provider lists at that call.

#### Scenario: A search after a restart finds the same tools
- **GIVEN** the production installation with a connected server whose tools are not `off`
- **WHEN** the core is restarted, and the owner asks Duq for something only that server's tools can answer
- **THEN** the model's reply in the journal holds a call of `tool_search` whose result names a tool of that server

### Requirement: The configuration of tool-discovery

The core SHALL read `DUQ_TOOLS_SEARCH_LIMIT`, the most tools one search returns, and `DUQ_TOOLS_LISTING_LIMIT`,
the most bytes of the servers' lines in the description of `tool_search`: each an integer, refused when it is not
above zero. Neither has a default in code: the core SHALL NOT start without one of them, and its error SHALL name
the variable.

#### Scenario: Pipeline: A limit of the discovery that is absent or not above zero stops the core
- **WHEN** the core is started without each of the two variables in turn, and with each equal to `0`
- **THEN** each start fails, and its error names the variable

### Requirement: The libraries of tool-discovery

The arguments of a call SHALL be checked against the tool's schema by `github.com/google/jsonschema-go`, through
`toolschema.Check(schema, arguments json.RawMessage) (reason string, err error)`. The score of a search is written
by hand: it is the rule of this capability, three for the name and one for the rest, and no library holds it.

#### Scenario: Pipeline: Arguments are checked through the whole schema
- **GIVEN** the deferred tool `a_x` whose schema requires, in the object `page`, the integer `size` of at least 1
- **WHEN** `tool_call` is called with `{"name":"a_x","arguments":{"page":{"size":0}}}`
- **THEN** the result is an error that begins with `a_x: `, and `a_x` has not run

### Requirement: The budget of tool-discovery

The working code of `internal/discovery`, lines that are neither blank nor comments, SHALL be at most 180, and its
tests at most 180.

#### Scenario: A change of the discovery stays within the budget
- **WHEN** a pull request that changes `internal/discovery` is read before it is merged
- **THEN** its description gives the lines of working code and of tests of the package before and after, and
  neither is above its number
