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

## From the full reading of the installer (every line, 21.12)

Findings of `full-scan-2026-12-21/result8.md` (`F-n`) and `result9.md` (numbers) in the process directory; the
executor reads each finding and the place whole, and stops and reports when the place is not as described.

- **R-1** (F-13, F-26) No flag that makes a function do nothing: the `if` lies in the caller; `pairOwner`,
  `giveNodeKey`, `handOver` and the file `node.go` are gone.
- **R-2** (F-18) One function tells a line of `.env` that is a variable; one table says who computes a key and
  whether it is derived. (F-21) The order of preference of a value is written once.
- **R-3** (F-19) One builder of a command; `replaceProgram` uses `internal/atomicfile`; `DeployOptions` holds only
  what `Options` does not. (F-20) The literal `http://127.0.0.1:` and the route are written once.
- **R-4** (F-25) Whether there is a terminal is a field of the options set by the program, not a type sniffed from
  a reader; the comments say where a command runs; `done` is named for what it asks; `closingNote` is inline.
- **R-5** (F-27, F-31) `OldOwner`, the variable `DUQ_TELEGRAM_OWNER_ID` and the pairing by it are deleted from the
  channel port, the adapter, the installer, `.env.example` and the tests: every installation keeps its owner in
  the database.
- **R-6** (F-28, F-29; result9 n.6) The finder of the public address returns the address and nothing else; the
  question of the edge is asked by its own finder; the forwarding line goes through the screen. The resolution of
  `.env` from kept values, the environment and answers is a pure function; `duq switch` calls it and builds no
  screen. The predicate of a public address lies where the core reads `DUQ_PUBLIC_URL`.
- **R-7** (result9 n.15, n.17, n.27; F-37) `screen`: the environment is given, not read; the colour profile is
  detected once; one constructor of the plain screen; the comment of `linkRows` says what calls it; the map of one
  flow in `wrap_test.go` is inline.
- **R-8** Tests (F-14 … F-17a, F-22, F-23, F-30 … F-36; result9 n.14, n.28): with the port of the stack in memory,
  the tests that compared an argv of `docker compose` with its copy assert the behaviour (the secret is on
  standard input and in no argument; the runtime's service is removed before the start); the menu is tested with
  adapters given as values; `TestTheWrittenConfigurationHoldsNoCredential` takes its variable from the chosen
  channel; no test names Telegram, `native`, `claude` or `agy`; no assertion helper (`checkHyperlink`,
  `checkNoButton`, `assertInterruptedOnce`); no `t.Logf` as an assertion; `rowOf` returns a value; the four lines
  that test `deployCommand` are gone.

## As implemented

- D-1: the calls the present code makes and the list lacked are added: `Program(ctx, extra, stdout, stderr, path,
  args...)` (the node's installer and the deployed `duq install`) and `Version(ctx, url)` (the version the core and
  the node report). The linter bounds an interface at five methods, so `Stack` holds `Compose`, `InCore`, `Shell`,
  `Program`, and `Release` embeds it with `Pull`, `CopyProgram`, `Version`; `Screen` embeds `Dialogue`, which gains
  `Line(text)` for the forwarding line (R-6). A command that ends with a status other than 0 is `ExitError`.
- D-3: `Engines` and `Channels` are maps of the adapters by name (the menus list them; the tests give them as
  values); the registries export `Adapters()`. `Options.Transport` is replaced by `Check`, the channel's check of a
  credential with its platform, which `cmd/duq` binds to the transport: `internal/install` imports no `net/http`.
  `Switch` and `Deploy` take `Options`; `Deploy` takes the `Release` besides.
- D-4: `CredentialAccepted` and `KeepCredential` (one function each for `duq credential --status` and
  `duq credential`), `NodeKey`, `SignIn`. The names of the secrets are those of `secret-names` (`secrets.Channel`,
  `secrets.Node`, `nodes.KeyHash`), so that `internal/provision` imports no adapter.
- D-6 with R-6: `public` asks the address by `askAddress` and the edge by `askEdge`; every question is asked by
  `find` before any variable is resolved, and `configuration.text`, the pure resolution, reads the answers. The
  scenario of the order is shown by the run that asks both once.
- D-8: the denial of `os/exec`, `net` and `net/http` is a rule of its own (`install-outside`), since a strict rule
  that allows `$gostd` lets them through.
- R-3: `CopyProgram` reads the program out of `docker cp <container>:/usr/local/bin/duq -` and writes it by
  `atomicfile.Write`.
