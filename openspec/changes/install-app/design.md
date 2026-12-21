## Decisions

- **D-1** Ports. `internal/install/ports.go` declares `Screen`, `Pairing`, `SignIn`, `Question`, `Option` and
  `Check` (moved from `screen/screen.go`, unchanged in shape) and `Stack`: `Compose(ctx, args []string, stdout,
  stderr io.Writer) error` (one `docker compose` command in the installation's directory), `InCore(ctx, stdin
  string, args ...string) error` with the streams it is given (a `duq` subcommand in the core's container),
  `Shell(ctx, command string, stdout, stderr io.Writer) error` (the runtime's installer), and for the deployment
  `Pull(ctx, image)`, `CopyProgram(ctx, image, path)`. The executor reads the present `command`, `compose`,
  `quiet`, `inCore`, `commands`, `deployCommand` and `copyProgram` and gives `Stack` exactly the calls they make,
  no more; a call the list above lacks is added to the design before it is written.
- **D-2** `internal/install/compose` implements `Stack` with `os/exec`, given the directory and `Environ`; it is
  the one place of the installer's commands and of their environment. `internal/install/screen` exports its two
  screens and one function that chooses between them by the terminal and returns `install.Screen`.
- **D-3** `Options` carries `Screen`, `Stack`, `Engines func(name string) (adapter, error)` and
  `Channels func(name string) (adapter, error)` in place of the files, the environment and the registries.
  `Switch` takes the same; `switch.go` builds no screen.
- **D-4** `internal/provision`: `Credential(ctx, store secrets.Store, check, name, value)`, `NodeKey(ctx, store,
  name, key)`, `SignIn(ctx, screen, login)` — the bodies of `credentialAccepted`/`keepCredential`,
  `keepNodeKey` and `signInUntilAccepted`, with their texts. `cmd/duq` parses flags, opens the store and calls.
- **D-5** `placed(adapter)` of `internal/install` returns the service that runs the engine, the profile of the
  stack and whether a runtime is installed; it is the only reader of the adapter's `Runtime` in the installer.
- **D-6** `public.go`: one function asks the address and, when there is one, the edge, and returns both; the two
  keys read its result. Nothing writes another key's cached value.
- **D-7** `internal/publicaddress.Valid(address string) bool`, the body of `install.PublicURL`; the core and the
  installer call it.
- **D-8** depguard: a strict rule for `internal/install` (the standard library without `os/exec`, `net`,
  `net/http`; `deploy`, `atomicfile`, the ports' packages, the adapter declarations of the engine and the channel,
  `publicaddress`), rules for `internal/install/compose`, `internal/install/screen` and `internal/provision`.
  A-2 and A-3 are restated.
- **D-9** Order: after `root-wiring` and `port-purity` are on `master` (it builds on their options and on the
  packages of the adapter declarations). Tests: the installer's unit tests are given a `Stack` in memory declared
  in the test files of `internal/install`; `test/compose` keeps running the real one.
