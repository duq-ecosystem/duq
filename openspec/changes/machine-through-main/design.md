## Context

`cmd/duq` is given what it opens outside its process as the struct `outside` (`outside.go`), filled by
`realOutside()` in `main` and by the tests with their own. Two things escaped it: the stack and the machine of the
installer, built as `compose.Stack{...}` and `compose.Machine{...}` in `install.go`, `switch.go` and `deploy.go`;
and the transport of the connectors, a literal.

`cmd/duq-node` has a file `outside.go` with one free function, `dialCore`, and names `internal/node/host` in the
function that runs the node. `host.Installation.Switch` and `host.InstallUnit` call `os.Executable` themselves.

## Structure

No package, port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `outside` of `cmd/duq-node` | New: `dial`, `executable`; filled in `main` | D-1 |
| `program` of `cmd/duq-node` | Holds `open outside`; `run` reads the path once and gives it to both commands | D-1, D-2 |
| `host.Installation` | A directory, given by its caller; `Switch` runs the `duq` of that directory | D-2 |
| `host.InstallUnit` | Takes the executable of the unit | D-3 |
| `outside` of `cmd/duq` | New fields `stack` and `machine`; the transport of the connectors is a clone | D-4, D-5 |
| `install.go`, `switch.go`, `deploy.go` of `cmd/duq` | The lines that name the stack and the machine call `p.open` | D-4 |

`cmd/duq-node` and `internal/node/host` import nothing new of this repository. `cmd/duq/outside.go` imports
`internal/install` and `internal/install/compose`, which `cmd/duq` imports already.

## Decisions

- **D-1 The node's `outside` is two functions.** `dial(addr)` returns the gRPC connection to the core;
  `executable()` the path of the running program. `main` fills them with `dialCore` and `os.Executable`. The node
  took both of the machine without being given them. The switch, the readiness and the unit are adapters of
  `internal/node/host` that take their values (a directory, a socket, an executable) from the composition root,
  which names them as it names every adapter.

  *Rejected:* fields for the switch, the readiness and the start of the unit: each forwards to its adapter and
  holds nothing `main` must give.

- **D-2 The path of the program is read once, by `run`.** `p.run` asks `p.open.executable()` after the check of the
  revision and gives the path to the command. `p.node` resolves its links with `filepath.EvalSymlinks`, after the
  configuration and before the dial, and gives `filepath.Dir` of it to `host.Installation`, a `string` as
  `host.Readiness` is.

- **D-3 The unit is of the executable it is given.** `host.InstallUnit(ctx, envFile, unitDir, executable, stderr)`;
  the path is not resolved, as before. Its text is `unitText`, a function of its two paths, tested in the package.

- **D-4 `outside` returns the stack and the machine of a description.** `stack func(compose.Stack) install.Stack`
  and `machine func(compose.Machine) install.Machine`. The commands keep building the description, with the host
  whose environment holds no variable of Duq; `realOutside()` returns the description itself, which implements the
  port. A test returns a stack of its own, and may keep the description to read what a program would be started
  with.

  *Rejected:* fields that take the directory, the input and the terminal apart: three shapes for three callers, in
  place of the struct that already holds them. *Rejected:* the audit's repairs of F184, named in the proposal.

- **D-5 The transport of the connectors is `http.DefaultTransport` cloned.** `DialContext` is replaced by the
  guarded dialer's, `Proxy` is set to nil. Every other field is the standard library's: `IdleConnTimeout`,
  `TLSHandshakeTimeout`, `ExpectContinueTimeout`, `MaxIdleConns`, `ForceAttemptHTTP2`. The standard library's
  documentation of `Transport.Clone` (<https://pkg.go.dev/net/http#Transport.Clone>): "Clone returns a deep copy of
  t's exported fields."; of `DefaultTransport` (<https://pkg.go.dev/net/http#DefaultTransport>): it "uses HTTP
  proxies as directed by the environment variables", which is why `Proxy` is cleared.

## Risks

- The dialer of the clone has no timeout and no keep-alive period of its own, as the literal's had none: the
  standard library's are fields of a dialer the clone replaces. A dial is bounded by the context of the call.
- `Installation.Switch` and the `systemctl` calls of `InstallUnit` stay without a test in the pipeline: they
  start programs. The production
  scenarios of `node-link` verify them.
