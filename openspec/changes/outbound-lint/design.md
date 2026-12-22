## Context

`.golangci.yaml` enables forbidigo with `analyze-types: true`. With it, forbidigo (v2.3.1, the version
`tools/deps/go.mod` pins through golangci-lint 2.16.0; source read in `forbidigo/forbidigo.go`) matches every
identifier and selector of a file against each pattern, as `<package name>.<name>` for a package's member, as
`<package name>.<type>.<method>` for a method called on a value, and also the bare name for an identifier. A type name
in a composite literal, a conversion or a declaration is a selector like any other, so a pattern can refuse a type.
A field key of a composite literal is an identifier whose object is the field: `Transport` in `http.Client{Transport:
t}` is matched as `http.Transport` and as `Transport`, and is reported by its source text, `Transport`.

Four places outside an `outside.go` open a connection or a listener today (`proposal.md`). The rule of unit tests
(`A-14`) already refuses, in tests and their doubles only, the listeners and dials of `net`, `http` and `httptest`,
and is excluded from the working code. Every `http.Client`
literal of the working code wraps a transport it is given: `internal/channel/telegram`, `internal/engine/native`
(twice), `internal/connectors/registry`, `internal/connectors/mcp` (twice), `internal/install/compose`,
`cmd/duq/healthcheck.go`, and `internal/engine/process/processtest`.

## Goals / Non-Goals

**Goals:** the linter refuses, in the working code outside a program's `outside.go`, every name of the standard
library and of the module's dependencies that opens a connection or a listener; the places move behind an
`outside.go`.

**Non-Goals:** a checker program of our own; a new linter; a new rule over tests; a change of which dialer refuses a
non-public address; a change of what any program does.

## Decisions

### D-1 One forbidigo pattern

One entry is added to `linters.settings.forbidigo.forbid`, after the one of `http.DefaultTransport`:

```
^(net\.(Dial|DialIP|DialTCP|DialTimeout|DialUDP|DialUnix|Dialer|Listen|ListenConfig|ListenIP|ListenMulticastUDP|
ListenPacket|ListenTCP|ListenUDP|ListenUnix|ListenUnixgram|FileConn|FileListener|FilePacketConn|Resolver|
DefaultResolver|LookupAddr|LookupCNAME|LookupHost|LookupIP|LookupMX|LookupNS|LookupNetIP|LookupPort|LookupSRV|
LookupTXT)|tls\.(Dial|DialWithDialer|Dialer|Listen)|http\.(Transport|Get|Head|Post|PostForm|ListenAndServe|
ListenAndServeTLS|Server\.ListenAndServe|Server\.ListenAndServeTLS)|httptest\.(NewServer|NewTLSServer|
NewUnstartedServer)|grpc\.(NewClient|Dial|DialContext)|pgxpool\.(New|NewWithConfig)|pgx\.(Connect|ConnectConfig)|
smtp\.(Dial|SendMail)|rpc\.(Dial|DialHTTP|DialHTTPPath)|jsonrpc\.Dial|syscall\.(Socket|Connect))$
```

(one line in the file), with the message `a program opens a connection or a listener in its outside.go alone and
gives it as a value`. The names are listed one by one, not by a prefix: `net\.Listen\w*` would refuse the interface
`net.Listener`, and `grpc\.Dial\w*` the type `grpc.DialOption`, which code that is given a connection uses.
Serving on a listener one is given (`http.Server.Serve`, `grpc.Server.Serve`) is not refused: it opens nothing.

### D-2 Two exclusions

Added to `linters.exclusions.rules`, beside the one of `http.DefaultTransport`:

- path `(^cmd/[^/]+/outside\.go$|^internal/node/host/readiness\.go$|_test\.go$|/[a-z]+test/[^/]+\.go$|^test/)`,
  linter forbidigo, text `in its outside\.go alone`: the programs' `outside.go`, the node's notification of readiness
  (D-5), and the tests with their doubles, which the rule of `A-14` holds; so the two rules hold disjoint files and
  no use is reported twice.
- linter forbidigo, text ``^use of `Transport` forbidden because "a program opens a connection``, on every path: the
  field key `Transport` of an `http.Client` literal, which forbidigo matches as `http.Transport` (Context) and reports
  by its bare source text. The type `http.Transport` is always reported as `http.Transport`, so it stays refused.

### D-3 What the linter cannot see

- A literal `http.Client{}` without the field `Transport`, in a file other than an `outside.go`, uses
  `http.DefaultTransport`. forbidigo matches names, and an absent field has none; refusing the type `http.Client`
  would refuse every wrapper of a given transport and every signature that takes a client. No maintained linter of
  golangci-lint expresses it: `exhaustruct` with `include: ['^net/http\.Client$']`, tried on this repository, demands
  that every literal name `CheckRedirect`, `Jar` and `Timeout`, and still accepts `Transport: nil`; it is not adopted.
  A transport that is nil at run time is refused by the constructors (D-6).
- A library's own default when it is given no client: `oauth2` without `oauth2.HTTPClient` in the context, the MCP
  SDK's transports without `HTTPClient`, `telego` without a caller. The linter reads this repository's files only.
- A value of an allowed type that opens a connection through a field left zero: `grpc.NewClient` is refused, so a
  gRPC client without `WithContextDialer` cannot appear outside an `outside.go`; but an `http.Server` given an `Addr`
  is refused only at `ListenAndServe`.
- A program started by `os/exec` that opens connections of its own (the vendors' CLIs, `docker`, `systemctl`).

### D-4 The moves

- `cmd/duq/engine.go`'s `dialEngine` moves into `cmd/duq/outside.go` as it is; it already dials through
  `outside.engineDial`.
- `cmd/duq-node/outside.go` is new and holds `dialCore(addr)`, the `grpc.NewClient(addr, insecure)` that `node.go`
  called inline; the connection is given to `internal/node` as a value, as before.
- `adapter.Config.Listen func(ctx context.Context, addr string) (net.Listener, error)`: set by
  `cmd/duq`'s `engineConfig` to `outside.listen` for an adapter with a runtime. `mcpbridge.Loopback(listen)` returns
  the bridge's `Listen`, which opens `127.0.0.1:0` by `listen` and serves the bridge there as before. The tests of the
  adapters keep `processtest.Bridge`, which serves in the test's process.

### D-5 The node's notification of readiness stays in its host adapter

Decided by the lead. `internal/node/host/readiness.go` dials systemd's Unix datagram socket with `net.Dialer`. That
socket is the node's own machine, which the node reaches through `internal/node/host` (`A-2`), not a way out to the
network; and the import rule of `cmd/duq-node` refuses `net`. So the dial stays where it is, and the exclusion of D-2
names that one file by its path.

### D-6 A constructor refuses a nil transport

Every constructor of this repository that wraps the `http.RoundTripper` it is given in an `http.Client` returns an
error for a nil one, which the composition root returns at start (`AGENTS.md`, "Raise on an unexpected condition"):

- `mcp.New` and `registry.New` (`internal/connectors`) now return `(*Client, error)`; `cmd/duq`'s
  `ConnectorsConfig.manager` returns their error, and the core returns it before it serves.
- `newBot` of `internal/channel/telegram`, which both the adapter's `New` and the installer's check of a token reach;
  both already return an error.

Not covered, because each cannot return an error without changing a declaration: `native.New` (the native engine),
whose signature is `adapter.Adapter.New`, `func(Config) engine.Engine`; it is listed for the lead and left as it is.
Neither a constructor: `compose.Machine`, a struct whose `Transport` the composition root fills, and
`cmd/duq/healthcheck.go`, the composition root itself; `processtest.Bridge` is a test double.

## Structure

- Packages changed: `cmd/duq`, `cmd/duq-node`, `internal/engine/adapter` (one field, imports `net`, allowed by its
  rule `$gostd`), `internal/engine/mcpbridge`, `internal/engine/claude`, `internal/engine/antigravity`,
  `internal/connectors/mcp`, `internal/connectors/registry`, `internal/channel/telegram`.
- No package, port, dependency or import rule is added.
- Library: forbidigo, already enabled; its matching read in its source, `forbidigo.go` of v2.3.1.

## Risks / Trade-offs

- A new name of a library that dials (a new dependency, a new function of the standard library) is not refused
  until it is added to the pattern. → A change that adds a dependency that opens connections adds its names to D-1.
- The exclusion of the bare `Transport` also lets through a dot-import of `net/http` that writes `Transport{}`.
  → The repository has no dot-import; review holds it.
