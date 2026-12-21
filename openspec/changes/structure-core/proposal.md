## Why

The owner found every spec wrong on 21.12.2026: a spec says what is observed and does not say how the code is
built, so an implementer is left with questions and the code grows without a bound. The six specs of the core
(`architecture`, `foundation`, `test-pyramid`, `input-types`, `secrets`, `owner-identity`) also still name NATS,
JetStream, an inbox and a bus that the repository no longer has, and several scenarios demand a test that shows
nothing.

## What Changes

- Each of the six specs gains, as requirements, how its code is built: its packages with their one duty and their
  imports, each port with the Go signature of every method and the errors it names, what is stored with the DDL
  verbatim and the names of the secrets, every variable with its type and what refuses it, the libraries by module
  path, and the budget of lines per package.
- Requirements that no longer say what the code does are replaced: the inbox, the three variables of `duq login`,
  the stack with NATS, the three forms of `duq`, the two variables of the core, the engine's key "of every engine"
  in the store, the contract of an inbox on JetStream, the systems "started once" that name NATS.
- Scenarios that demand a test which shows nothing are removed: a variable nobody reads is not read, a JSON file
  parsed a second time, a table that does not exist, the text of `AGENTS.md` against phrases from it.
- The budget is stated as numbers. The share of this group is 800 lines of working code; the smallest honest
  numbers come to 2 043, of which the composition root `cmd/duq` is 1 183. `design.md` says why.
- No code and no test changes in this change. Where the stated structure is not the code's yet, a change in flight
  builds it, or the gap is listed in `design.md` and has a task.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the layers, the strict import rule of every package, the values of a conversation, the ports of
  the journal and of the tools, the table `events`, the table of models checked at the start.
- `foundation`: the commands of `duq`, every variable the core and its commands read, the inbound HTTP adapter, the
  reader of the configuration, the replacement of a file, the migrations, the version; the stack without a broker.
- `test-pyramid`: the packages of doubles and their contract suites, the libraries of the tests, the budget of the
  tests; the integration tests on one Postgres.
- `input-types`: where the kinds of an input are decided and the stored form of an input.
- `secrets`: the port, the one place of a secret's name, the form of a sealed value, the table `secrets` and the
  kinds it keeps; the key of an engine without a runtime.
- `owner-identity`: the port of the identity, the pairing's three functions, the tables `users` and
  `channel_accounts`.

## Impact

Code: none. Specs: the six capabilities above. Stored: nothing new; the DDL stated is that of
`internal/migrations/0001_schema.sql` as it is. Dependencies: none added by this change; `code.dny.dev/ssrf` is
named as the change `edge-faults` adds it. Absent on purpose: a step of the pipeline or a program that counts lines
(the budget is read off the commit production runs, with the count the pull request already states); an acceptance
document; any new key, timer, limit or check. Requirements of `architecture` about the engine adapters, the
channel adapter, the connectors and the node's link are kept as they are: their structure is stated by the specs
of their own groups. `input-types` keeps `The stack has no message broker` untouched: the change
`stack-file-tests` replaces it.
