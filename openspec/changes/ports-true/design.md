## Context

The change is implemented after `core-survives`, `connector-faults`, `runtime-contract` and `pipeline-trust`, on the
tree they leave. Every line number below is of `master` at 4a044c5; where one of the four moves the code, the name
is the guide, not the number.

Facts of `master` that decide the design:

- `internal/api/lookup.go` declares `informer`, one method of `nodes.Nodes`; `cmd/duq` holds `*link.Link` and calls
  `SwitchEngine` in a closure given to `enginecommand.New`. Nothing takes `nodes.Nodes`.
- `nodes.ValidName` is called in `cmd/duq/core.go` (the type `nodeName`), `cmd/duq-node/node.go`,
  `internal/api/lookup.go`, `internal/nodes/link/link.go` and `internal/provision/provision.go`; `nodes.ValidKey` in
  `cmd/duq-node/node.go` and `internal/provision/provision.go`. `link.Authenticate` hashes any text as a key.
- `link.answered` returns `node disconnected` for every status but `Unknown`.
- `link.Link.kept` is a map of the latest tunnel of a name under a mutex, beside
  `grpctunnel.TunnelServiceHandler`, which keeps every reverse tunnel and its affinity key.
- `approval.turnView.requestApproval` returns the error of `Recorder.Record`; `agent.turnRecorder.Record` returns nil.
- `install.Deploy`, the one caller of `install.Core`, has no test (`AGENTS.md`: never a test of `duq deploy`).
- `cmd/duq-node` is five files: `main.go`, `node.go`, and three that reach the machine: `switch.go` (`os/exec`),
  `ready.go` (`net`), `install.go` (`os`, `os/exec`).
- The unit tests of `master` open no listener, dial nothing and import no `pgx` (read by `grep`); the rules are
  added so that it stays so.

Read in the module cache, `github.com/jhump/grpctunnel` v0.4.0:

- `handler.go`, `openReverseTunnel`: the channel is added to the handler's registry before `OnReverseTunnelOpen` is
  called, so `AllReverseTunnels()` holds the new tunnel when `accept` runs.
- `handler.go`, `multiChannel.Invoke`: `status.Errorf(codes.Unavailable, "no channels ready")` when the key has no
  tunnel at the call.
- `tunnel_client.go`, `close`: every stream of a closed channel is cancelled, and a cancelled stream ends with
  `codes.Canceled`; `newStream` on a closed channel answers `codes.Canceled`, `channel is closed`.
- `tunnel_server.go`: a method the node does not serve ends with `codes.Unimplemented`.

Read in `google.golang.org/grpc/metadata`: `ValueFromIncomingContext(ctx, key) []string`.

## Goals / Non-Goals

**Goals:** a port is what its consumers take; a value with a rule is a type whose parser is the rule; the link's
outcomes follow the status; both composition roots keep `A-2` as written; the linter holds for tests what
`AGENTS.md` says; the contract of the nodes port covers the port; the documents say what the code does; less Go.

**Non-Goals:** a decision on a channel without buttons; a change of `duq.node.v1`; a split of `adapter.Config`; one
lookup of an adapter by name; a move of the sign-in loop; any new mechanism.

## Decisions

### D-1 `nodes.Name` and `nodes.Key`

```go
// Name is the name of a node. Only ParseName builds one.
type Name struct{ text string }

func ParseName(text string) (Name, error)        // ErrInvalidName for a text outside the pattern
func (n *Name) UnmarshalText(text []byte) error  // ParseName
func (n Name) String() string

// Key is a node's key: KeyDigits hexadecimal digits. Only ParseKey builds one.
type Key struct{ text string }

func ParseKey(text string) (Key, error)          // ErrInvalidKey
func (k *Key) UnmarshalText(text []byte) error   // ParseKey
func (k Key) Text() string
func (k Key) Hash() string                        // lowercase hexadecimal SHA-256 of the text
func (k Key) String() string                      // "[node key]"
func (k Key) GoString() string                    // "[node key]"
func (k Key) LogValue() slog.Value                // "[node key]"
```

`ErrInvalidKey` is `fmt.Errorf("the node's key is not %d hexadecimal digits", KeyDigits)`, the text
`provision.ErrNodeKeyForm` had, so `duq node` prints what it printed. `KeyDigits` stays exported: the installer
makes a key of that length. `ValidName`, `ValidKey`, `KeyHash`, the exported `NamePattern` and
`provision.ErrNodeKeyForm` go; the pattern's text is the argument of the one `regexp.MustCompile`.

A struct with an unexported field, not `type Name string`: a named string is built by any conversion and by any
untyped constant, so the rule would again be held by nobody. The key's text is read by `Text` alone: `String` and
`GoString` are `[node key]`, which `fmt` prints for `%v`, `%+v`, `%#v`, `%s`, `%q`, `%x` and `%X`, of a key and of a
struct that holds one (vet refuses any other verb of a key), and `LogValue` is `[node key]`, the key in a log record.
The test `TestAKeyIsNeitherFormattedNorLogged` formats a key and a struct holding it by those verbs and logs both by
the JSON and the text handler of `log/slog`, and finds the text nowhere. The zero `Name` and the zero `Key` hold the empty text; no parser
returns them without an error, and the port asked for the zero name answers `ErrNotConnected` as for any name
without a node.

Who takes the values:

| Place | Before | After |
|---|---|---|
| `cmd/duq` `config.NodeName` | `nodeName` with its own `UnmarshalText` | `nodes.Name` |
| `cmd/duq/node.go` | `--name` and the standard input as texts, checked in `provision.NodeKey` | `nodes.ParseName` of the flag, `nodes.ParseKey` of the line, in that order, each error returned as it is |
| `provision.NodeKey` | two checks, then `Put` | `NodeKey(ctx, store secrets.Store, name nodes.Name, key nodes.Key) error`: the one `Put` of `key.Hash()` under `secrets.Node(name.String())` |
| `cmd/duq-node` `config` | `Name`, `Key` as `string`, two checks with their own texts | `Name nodes.Name`, `Key nodes.Key`; the reader of the configuration names the variable |
| `node.NewService`, `node.Run` | `name string`, `key string` | `name nodes.Name`, `key nodes.Key`; the metadata is `name.String()` and `tunnel.KeyScheme + key.Text()` |
| `link.Authenticate` | `ValidName`, then `KeyHash` of any text | `ParseName` and `ParseKey` of the two metadata values; an error of either is `errRefused`; then `key.Hash()` |
| `api.lookup` | `ValidName` of the path value | `ParseName`; its error's text is the body of the 400 |

`duq node --name Alpha.1` with a key of a wrong form prints `duq: invalid node name`: the name is parsed first, as
it was checked first.

### D-2 The port `nodes.Nodes`

```go
type Nodes interface {
    // Version asks the node name for the version it runs, under the request identifier requestID.
    Version(ctx context.Context, name Name, requestID string) (string, error)
    // SwitchEngine asks the node name to switch the engine of its installation to engine.
    SwitchEngine(ctx context.Context, name Name, requestID, engine string) error
}
```

`nodes.Info` goes. `link.Version` calls the RPC `Info` and returns `GetVersion()`; it does not read `GetName()`. The
message `InfoResponse` and the node's handler are not changed (`A-16`: removing a field breaks a published message).
`api.Core(log, ping, revision, nodes nodes.Nodes)`; the body of a 200 is `nodeInfo{Name: name.String(), Version:
version}`. The closure of `cmd/duq` given to `enginecommand.New` calls `s.nodes.SwitchEngine(ctx, cfg.NodeName,
requestID, engine)`; `server.nodes` stays `*link.Link`, because the root also registers its service and its
interceptor.

The answers of the port, in this order: the context's error when the context has ended before the call, whether
the name has a node or not; `ErrNotConnected` for a name the nodes do not hold; the version or nil of a node that
answered; a `*RemoteError` of the node's text for a node that failed; and the `*RemoteError` of the text
`node disconnected` alone for a request whose node went away while it waited. A node goes away in two steps on the
link: its tunnel ends, then the library's handler drops it from its lists. Between the two a call finds the ended
tunnel and answers `node disconnected`, and after the second `ErrNotConnected`; the port allows either in that
window, and promises `ErrNotConnected` only once the nodes no longer hold the node. The contract asserts that alone:
its `leave` returns once the nodes no longer hold the node (D-10), and each case has one outcome.

### D-3 The link

`client(ctx, name)` returns `ctx.Err()` when the context has ended, before it asks the handler for the name's
tunnel, then `nodes.ErrNotConnected` when the name has none. `answered(ctx, err)` returns, in this order:

1. `ctx.Err()` when the context has ended;
2. for `codes.Canceled`, the tunnel's end: `errDisconnected`, the `*nodes.RemoteError` of the text
   `node disconnected` alone; the text of the gRPC status is not part of the port's error;
3. for `codes.Unavailable`, no tunnel at the call: `nodes.ErrNotConnected`;
4. for every other status: `&nodes.RemoteError{Cause: status.Convert(err).Message()}`.

The four are one `switch` on `status.Code(err)`. Outcome 4 is what `Unknown` was, now also for `Unimplemented` and
for the library's `Internal` protocol errors: each is something the node's side said, and its text reaches the
owner in `Engine not switched: <text>` and the lookup in `node error: <text>`.

`accept(ch)` closes every other tunnel of the same name it finds in `l.tunnels.AllReverseTunnels()`, then calls
`Accepted` as today. The fields `mu` and `kept` and the import of `sync` go. The affinity key of the handler and the
key of `KeyAsChannel` are both the name's text, a `string`: the handler compares keys as `any`, so the two must be
one type. `AffinityKey` returns `value(ch.Context(), tunnel.NameHeader)`, which `Authenticate` has parsed before the
tunnel reached the handler, and `client` asks `KeyAsChannel(name.String())`.

`value(ctx context.Context, key string) string` returns the first value of `metadata.ValueFromIncomingContext(ctx,
key)`, or the empty text; `name` and `first` go, and `Authenticate` reads the metadata once a header.

`link.New(keys secrets.Store) *Link`; the interface `Keys` goes. `New` returns `newLink(keys, nil)`; the unexported
`newLink(keys secrets.Store, closed func(grpctunnel.TunnelChannel)) *Link` builds the handler with `closed` as its
option `OnReverseTunnelClose`. The tests of the package `link`, in the package itself, build the link by `newLink`
to wait for a tunnel's close (D-10); the package exports no test hook.

### D-4 `secrets.Name`

```go
// Name is the name of a secret, <kind>/<name>. Only Channel, Engine, Node, Connector and OAuth build one.
type Name struct{ text string }

func (n Name) String() string

func Channel(adapter string) Name
func Engine(adapter string) Name
func Node(name string) Name
func Connector(name string) Name
func OAuth(name string) Name

type Store interface {
    Get(ctx context.Context, name Name) (string, error)
    Put(ctx context.Context, name Name, value string) error
    Delete(ctx context.Context, name Name) error
}
```

`secrets.Node` takes a `string`, not a `nodes.Name`: a port imports the standard library only. The adapter of
Postgres passes `name.String()` to its statements and to the sealer, whose additional data is the name's text as
before; the store in memory keys its map by `Name`. `credentials/store.Credentials.name`, the two helpers
`readSecret` and `writeSecret` of `internal/connectors/manager/vault.go`, `provision` and `cmd/duq/channel.go`
change the type of a parameter or a field and nothing else.

### D-5 Interfaces that go

- `agent.Gate`: `agent.Parts.Gate` is `*approval.Gate`. `New` still refuses a nil one with `agent: no Gate`. The
  fields `approvals.execute` and `turns.tools` stay functions; they are filled from the same two methods.
- `pairing.Owners`: `pairing.Owner(ctx, ids identity.Identity, ch channel.Pairing, name, code string)`.
- `approval.Recorder`: `Record(p Pending)`. `requestApproval` calls it and returns the confirmation text;
  `agent.turnRecorder.Record` is the one append. The test recorders of `internal/approval` and
  `internal/discovery` lose their error and their context.
- `api.informer`, `link.Keys`: D-2, D-3.

### D-6 `Machine.Version`

`install.Machine` gains `Version(ctx context.Context, port, path string) (version string, err error)`, with the
comment `Core.Version` had; `install.Core` and `DeployOptions.Core` go; `install.Deploy` calls `o.Machine.Version`.
`compose.Machine` becomes `struct { Host; Transport http.RoundTripper }` and takes the method of `compose.Core`
unchanged; `compose.Core` and its assertion go. `cmd/duq/deploy.go` builds `compose.Machine{Host: machine,
Transport: p.open.transport}`; the installer's machine of `cmd/duq/install.go` is built without a transport, for it
never asks a version. The machine in memory of the tests of `internal/install` gains the method, which fails the
test when it is called.

*Alternative rejected:* the request moved into `internal/install`. The rule `install-outside` refuses `net/http`
there: the installer reaches the network through its ports.

### D-7 `internal/provision`

```go
// Credential returns the credential kept for the channel named name, and whether one is kept.
func Credential(ctx context.Context, store secrets.Store, name string) (credential string, kept bool, err error)
```

`CredentialAccepted` calls it and returns false without a kept credential. `defaultChannel` of
`cmd/duq/channel.go` calls it and, without a kept one, returns its present error `the channel <name> has no
credential; run the install command on the server`. `secrets.Channel` is then called in two places of the working
code: `Credential` and `KeepCredential`. `NodeKey` is D-1. `SignIn` and `Screen` are not changed.

### D-8 `internal/node/host`

Three files move from `cmd/duq-node` to the new package and export what `cmd/duq-node` calls:

| File of `cmd/duq-node` | File of `internal/node/host` | Exported |
|---|---|---|
| `switch.go` | `installation.go` | `type Installation struct{}` with `Switch` (as `pipeline-trust` leaves it, without an environment of its own) |
| `ready.go` | `readiness.go` | `type Readiness string` with `Ready` |
| `install.go` | `unit.go` | `InstallUnit(ctx context.Context, envFile, unitDir string, stderr io.Writer) error` |

`cmd/duq-node/node.go` builds `node.NewService(cfg.Name, p.revision, log, host.Installation{},
host.Readiness(cfg.NotifySocket))`; `main.go` calls `host.InstallUnit`. The tests of the refusals of
`duq-node install` stay in `cmd/duq-node`, for they call the program's function. The unit test of `host` holds the
readiness under no service manager; `test/integration` holds the datagram
`READY=1` on a socket of the test and the error of a socket nobody listens on. Starting `systemctl` and `duq`
only the production installation shows.

### D-9 The linter

All in `.golangci.yaml`; every rule below is seen to refuse a probe file before the probe is deleted.

1. `deny: *machine` in the rules `pairing`, `command-engine` and `toolschema`.
2. The rule `duq-node`: `allow` is `$gostd`, `internal/environment$`, `internal/node$`, `internal/node/host$`,
   `internal/nodes$`, `internal/programs$`, `internal/version$`, `google.golang.org/grpc`; `deny` is `os/exec` and
   `net$`, with `the node reaches the machine through internal/node/host (A-2)`.
3. A strict rule `node-host` for `**/internal/node/host/*.go`: `$gostd`, `internal/atomicfile$` and
   `internal/programs$`, the name of the command `switch`. Its directory
   is added to the exclusions of `unnamed`.
4. The rule `node` allows `internal/nodes$`.
5. The rule `unit-tests` also denies `github.com/jackc/pgx` and `database/sql$`, with `a database is opened only in
   test/integration (A-14)`.
6. `forbidigo`, which already analyses types, gains three patterns with the message `a unit test opens no listener
   and no connection (A-14)`: every function of `net` that listens, dials or makes a connection of a file
   (`Listen`, `ListenPacket`, `ListenTCP`, `ListenUDP`, `ListenMulticastUDP`, `ListenUnix`, `ListenUnixgram`,
   `ListenIP`, `Dial`, `DialTimeout`, `DialTCP`, `DialUDP`, `DialUnix`, `DialIP`, `FileListener`, `FileConn`,
   `FilePacketConn`) with `ListenConfig.Listen`, `ListenConfig.ListenPacket`, `Dialer.Dial` and
   `Dialer.DialContext` as one alternation; `http.ListenAndServe`, `http.ListenAndServeTLS`,
   `http.Server.ListenAndServe` and `http.Server.ListenAndServeTLS`; and
   `^httptest\.(NewServer|NewTLSServer|NewUnstartedServer)$`. Two exclusions let the working code and the two
   integration packages through: `path-except: (_test\.go|/[a-z]+test/[^/]+\.go)$`, the working code but the files
   of a double, which are a part of the unit tests, and `path: ^test/(integration|compose)/`, each for `forbidigo`
   and the text `a unit test opens no listener`.
7. One rule `only-<package>` a row of the table "Who imports what" below, in the block style of the file:

   ```yaml
   only-pairing:
     files: ["!**/internal/pairing/*", "!**/cmd/duq/*", "!**/test/**"]
     deny: [{pkg: github.com/duq-ecosystem/duq/internal/pairing$, desc: *only}]
   ```

   `files` has no `$test` and no `!$test`: the rule is for every file. `desc` is one anchored text, `a package is
   imported only by the packages its row of AGENTS.md names, in tests too (A-3)`.
8. The rule `application-tests` is deleted: every package below a port that is no double has its `only-` rule, and
   none lets `internal/agent` through.
9. The strict rules hold for test files: no rule but `node` has `!$test` in its `files`. What a package's tests
   import beyond its working code is listed in its rule after the comment `Its tests also import`: the package
   itself, for a test of the package `<name>_test`, the doubles it runs on, and the packages its row of `AGENTS.md`
   names for its tests. The tests of `internal/node` join the node to the link over `bufconn`, whose dialer returns
   a `net.Conn`, so the rule `node` keeps `!$test` and the strict rule `node-tests`, for
   `**/internal/node/*_test.go`, allows what `node` allows and what the tests import, `net` among it. The tests of
   the packages of a shared rule (`standard-library`, `port`, `tools`) are in their packages, so that the rule does
   not let one of its packages import another. Each of the eleven doubles has its rule `only-<port>-<port>test`,
   which denies it to every file that is no test outside `test/` and its own directory (and, for `toolstest`,
   `internal/engine/enginetest`, which runs on it), one rule a row of `AGENTS.md`: a double in a strict rule's list
   is thus a test's import alone.
10. The rule `only-install-screen-screentest` lets `internal/install/screen` and `test/` through, as the row of
    `screentest` says.
11. The rule `only-programs` lets through the six importers of `internal/programs` its row names: `internal/api`,
    `internal/install`, `internal/install/compose`, `internal/node/host`, `cmd/duq` and `cmd/duq-node`.

### D-10 The contract of the nodes port

```go
// Peer is what a node of the contract answers.
type Peer struct {
    Version string // answered to Version
    Cause   string // not empty: every request fails with it
    Waits   bool   // every request waits until the node is taken away
}

// Contract runs the contract of nodes.Nodes on what open returns: nodes with no node connected, and connect, which
// connects a node of a name and returns leave, which takes it away and returns once the nodes no longer hold it.
func Contract(t *testing.T, open func(t *testing.T) (n nodes.Nodes, connect func(name nodes.Name, peer Peer) (leave func())))
```

The cases are the eight of the scenario `Pipeline: The link and the nodes in memory keep one contract`, each with
one outcome; a `*RemoteError` is checked by its cause and by its whole text, which is the cause alone. `Name(t,
text)` of `nodestest` is the one helper of a test that parses a name or ends the test; the tests of the contract, of
the lookup, of the link, of the node and of `test/integration` use it. For the nodes
in memory `connect` is `Memory.Connect(name, peer)`, which replaces `Hold` and `Fail`; a waiting request blocks on a
channel `leave` closes. For the link the test `TestLinkKeepsTheContract`, in the package `link`, builds the link by
`newLink` (D-3) and serves it over `bufconn`; `connect` opens the tunnel of a `NodeService` of the test that answers
by the `Peer`, and returns once the node is told `Accepted`; a peer that waits waits for the end of the test, so
that it answers nothing of its own before its tunnel ends; `leave` closes the tunnel from the node's side and waits
for the call of `closed`, the handler's option `OnReverseTunnelClose`. The handler calls that option before it drops
the tunnel from its own lists, so `closed` calls the channel's `Close`, which drops it at once: `leave` returns once
the link no longer holds the node. No sleep. `Memory.Asked` stays, for the test of the lookup reads it;
`TestMemoryRecordsTheRequestIdentifiersOfInformationAndSwitches`, a test of the double alone, is deleted. The cases
of `link_test.go` the contract now holds (`a node that disconnected is not connected`, `a request waiting when the
tunnel ends`) are deleted there.

### D-11 The documents

`docs/architecture.md`:

- `A-2`: `internal/node/host` as the adapter of the node's application ("what the node's application asks of the
  machine is implemented in `internal/node/host`, which `cmd/duq-node` alone imports"); `internal/provision` as "the
  use cases of `duq credential`, `duq node` and `duq login`", in place of "keeps what the core's commands keep";
  "a package that takes a port takes the port's interface and declares no copy of it".
- `A-3`: "Every rule holds for test files as well: what a package's tests import beyond its working code is named
  in its rule, a double is imported by test files only, and a package imported only by some is imported only by
  them in a test, but in `test/integration` and `test/compose`, which import anything" in place of "Test files may
  import anything"; `internal/pairing`, `internal/command/enginecommand` and `internal/toolschema` in the list of what
  reaches nothing of the machine; "The tests of a composition root call the function its `main` calls, given the
  ports in memory and the transports of the test" in place of "build it of the real adapters, as the program does";
  a unit test opens no listener, dials nothing and imports no database driver.
- `A-11`: after "A runtime's own session is a cache the adapter manages": "its identifier is an opaque text the port
  returns and takes back, kept by the application in the journal and read by no code outside the adapter".

`AGENTS.md`: the rows of `cmd/duq-node` (the root: configuration, connection, wiring), `internal/node/host` (new),
`internal/nodes` (the values `Name` and `Key` in place of the check and the hash), `internal/nodes/nodestest`,
`internal/nodes/link`, `internal/node`, `internal/secrets` (`Name`), `internal/approval` (no `agent.Gate`; the tests
of `internal/discovery`), `internal/agent` (no port `Gate`), `internal/pairing`, `internal/provision` (the tests of
`internal/engine/native`), `internal/engine/adapter` (the tests of `internal/install/screen`), `internal/engine/mcpbridge`
(`processtest`), `internal/install/compose` (the ports `Stack` and `Machine`), `.golangci.yaml`.

## Structure

### Packages

Only what the change touches. "Imports" is of this module and of libraries; every package also imports the standard
library, the inner ones without `net`, `net/http`, `os`, `os/exec`, `database/sql` and `syscall`.

| Package | Duty | Imports | Imported only by |
|---|---|---|---|
| `internal/nodes` | The port `Nodes`; the values `Name` and `Key`; `ErrNotConnected`, `RemoteError`, `ErrInvalidName`, `ErrInvalidKey`, `KeyDigits` | nothing | anyone |
| `internal/nodes/link` | `Nodes` over the tunnels the nodes open; the check of a node's key | `internal/nodes`, `internal/secrets`, `internal/tunnel`, `internal/gen/duq/node/v1`, gRPC, `grpctunnel` | `cmd/duq`; the tests of `internal/node` |
| `internal/nodes/nodestest` | `Memory`, `Peer`, `Contract` | `internal/nodes` | tests |
| `internal/tunnel` | The metadata of a tunnel | nothing | `internal/nodes/link`, `internal/node` |
| `internal/node` | The node's application: `Service`, `Run`, the ports `Installation` and `Readiness` | `internal/nodes`, `internal/tunnel`, `internal/gen/duq/node/v1`, gRPC, `grpctunnel`, `backoff/v5` | `cmd/duq-node` |
| `internal/node/host` (new) | The node's side of the machine: `Installation`, `Readiness`, `InstallUnit` | `internal/atomicfile`, `internal/programs` | `cmd/duq-node` |
| `cmd/duq-node` | The node's composition root: `main.go`, `node.go` | `internal/environment`, `internal/node`, `internal/node/host`, `internal/nodes`, `internal/programs`, `internal/version`, gRPC | nothing |
| `internal/api` | The inbound HTTP adapter; takes `nodes.Nodes` | `internal/connectors`, `internal/nodes`, `internal/programs`, `httpsnoop` | `cmd/duq` |
| `internal/secrets` | The port `Store`; the value `Name` and its five functions | nothing | anyone |
| `internal/approval` | The gate; `Pending`, `Recorder` | `internal/tools` | `cmd/duq`, `internal/agent`; the tests of `internal/discovery` |
| `internal/agent` | The application; holds `*approval.Gate` | as before | `cmd/duq` |
| `internal/pairing` | `Code`, `Owner` | `internal/channel`, `internal/identity` | `cmd/duq` |
| `internal/provision` | `Credential`, `CredentialAccepted`, `KeepCredential`, `NodeKey`, `SignIn`, `Screen` | `internal/engine/adapter`, `internal/nodes`, `internal/secrets` | `cmd/duq`; the tests of `internal/engine/native` |
| `internal/install` | The installer; the ports `Screen`, `Stack`, `Machine` | as before | `cmd/duq`, `internal/install/compose`, `internal/install/screen` |
| `internal/install/compose` | `Stack` and `Machine` on Docker Compose and the host | `internal/atomicfile`, `internal/install`, `internal/programs` | `cmd/duq` |

### Who imports what: the rules `only-<package>`

Each row is one rule of D-9. "Lets through" is beside the package's own directory and `test/`. A directory in
italics is there for its tests alone, by a scenario's demand.

| Package | Lets through |
|---|---|
| `internal/api`, `internal/pairing`, `internal/discovery`, `internal/models`, `internal/install/compose` | `cmd/duq` |
| `internal/command/enginecommand`, `internal/channel/registry`, `internal/engine/registry`, `internal/engine/remote` | `cmd/duq` |
| `internal/connectors/manager`, `internal/connectors/mcp`, `internal/connectors/postgres`, `internal/connectors/registry` | `cmd/duq` |
| `internal/credentials/file`, `internal/credentials/store` | `cmd/duq` |
| `internal/identity/postgres`, `internal/journal/postgres`, `internal/secrets/postgres` | `cmd/duq` |
| `internal/approval` | `cmd/duq`, `internal/agent`, *`internal/discovery`* |
| `internal/provision` | `cmd/duq`, *`internal/engine/native`* |
| `internal/nodes/link` | `cmd/duq`, *`internal/node`* |
| `internal/node`, `internal/node/host` | `cmd/duq-node` |
| `internal/tunnel` | `internal/nodes/link`, `internal/node` |
| `internal/toolschema` | `internal/discovery`, `internal/connectors/manager` |
| `internal/channel/telegram` | `internal/channel/registry` |
| `internal/channel/adapter` | `internal/channel/telegram`, `internal/channel/registry`, `internal/install`, `cmd/duq` |
| `internal/engine/native`, `internal/engine/claude`, `internal/engine/antigravity` | `internal/engine/registry` |
| `internal/engine/transcript` | `internal/engine/claude`, `internal/engine/antigravity` |
| `internal/engine/process` | `internal/engine/claude`, `internal/engine/antigravity`, `internal/engine/process/processtest` |
| `internal/engine/step` | `internal/engine/native`, `internal/engine/claude`, `internal/engine/antigravity`, `internal/engine/process` |
| `internal/engine/mcpbridge` | `internal/engine/process`, `internal/engine/claude`, `internal/engine/antigravity` |
| `internal/engine/adapter` | the three engine adapters, `internal/engine/process`, `internal/engine/registry`, `internal/engine/enginetest`, `internal/credentials/file`, `internal/credentials/store`, `internal/install`, `internal/provision`, `cmd/duq`, *`internal/install/screen`* |
| `internal/install/screen/screentest` | *`internal/install/screen`* |

Thirty-six rules. A test found to import against a row that this table does not name is not let through by the
implementer: it is reported, and the owner decides between the test and the row.

### Ports

`nodes.Nodes` (D-2), `secrets.Store` (D-4), `approval.Recorder` (D-5), `install.Machine` (D-6),
`node.Installation` and `node.Readiness` (unchanged; implemented by `internal/node/host`). Gone: `agent.Gate`,
`pairing.Owners`, `api.informer`, `link.Keys`, `install.Core`.

### Stored

Nothing changes: the table `secrets` and the row `node/<name>` as before.

### Configuration

No variable is added, renamed or removed. `DUQ_NODE_NAME` and `DUQ_NODE_KEY` are read into `nodes.Name` and
`nodes.Key`, by the core (`DUQ_NODE_NAME`) and by the node (both); a value of another form is refused with the
variable's name and the parser's error. None has a default in code.

### Libraries

None added. `google.golang.org/grpc/metadata.ValueFromIncomingContext` and
`grpctunnel.TunnelServiceHandler.AllReverseTunnels` are used in place of code written by hand. By hand, on purpose:
the two parsers, a regular expression and `hex.DecodeString` of the standard library.

### What depends on what

```
cmd/duq-node ──► internal/node ──► internal/nodes ◄── internal/nodes/link ◄── cmd/duq
     │                 │                 ▲                    │
     └──► internal/node/host   internal/tunnel ◄──────────────┤
                                         internal/api ──► internal/nodes
                                         internal/secrets ◄───┘
```

`internal/node/host` imports nothing of the node's application: it implements the two interfaces by their method
sets. Nothing new imports `internal/secrets`, and `internal/secrets` imports nothing.

### Estimated working lines

Go without blank lines and comments; tests, doubles and the files of this change are not counted. `.golangci.yaml`
is counted apart.

| Task | Go added | Go removed | Linter added | Linter removed |
|---|---|---|---|---|
| 1 the values `Name` and `Key` and who takes them | 32 | 33 | 0 | 0 |
| 2 the port `Nodes`, `api` takes it | 0 | 4 | 0 | 0 |
| 3 the link: statuses, the library's registry, the metadata, `secrets.Store` | 15 | 26 | 0 | 0 |
| 4 `secrets.Name` | 2 | 0 | 0 | 0 |
| 5 `agent.Gate`, `pairing.Owners`, `Recorder` | 0 | 12 | 0 | 0 |
| 6 `Machine.Version` | 5 | 9 | 0 | 0 |
| 7 `provision.Credential` | 9 | 8 | 0 | 0 |
| 8 `internal/node/host` | 5 | 4 | 16 | 1 |
| 9 the linter | 0 | 0 | 126 | 33 |
| **Total** | **68** | **96** | **142** | **34** |

The Go gets smaller by about 28 lines. The linter's configuration grows by about 108: 106 of them are the
thirty-five rules of three lines and their anchored text.

## Risks / Trade-offs

- Two tunnels of one name opened at the same moment close each other, where the map let the later one win → a node
  opens one tunnel at a time, and each of two programs with one key opens its next after its backoff, so one of them
  ends as the later; the scenario `Pipeline: A second tunnel of a name closes the first` stays.
- The statuses of the tunnel's end are read in the library's source, not in its documentation → the contract's case
  of a waiting request and the link's test of a call the node does not serve show both on the real library; a status
  other than the ones read stops the task and is reported, not branched over.
- A node older than the core that lacks an RPC is now told with gRPC's text (`method SwitchEngine not implemented`)
  → it is the truth; the server's node is deployed with the core.
- The linter's configuration grows → decision 7 of the proposal.
- `forbidigo` matches a method by the name of its receiver's type; an alias or an embedded `net.Dialer` is matched
  by the type the call resolves to → the probe file of task 9.3 calls each form the scenario names.
- A struct value cannot be compared with a text in a test by `==` → the tests compare `String()`.

## Migration Plan

One pull request on top of the four. Nothing stored changes, so the deployment is the usual one: the core and the
server's node are replaced together by `duq deploy`, and the node opens its tunnel under the same name and key.
Rollback is the deployment of the previous commit.

## Open Questions

None for the implementer. The seven decisions taken by recommendation are in the proposal.
