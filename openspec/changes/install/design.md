# Design

## Context

Checked before this design: the Antigravity CLI is installed by the vendor's command
`curl -fsSL https://antigravity.google/cli/install.sh | bash`, which puts the executable at `~/.local/bin/agy`;
`agy login --status` exits with 0 when signed in and 1 otherwise; `agy login --no-browser` prints a link and reads an
authorization code from its terminal; the sign-in is kept in `antigravity-cli/antigravity-oauth-token` under the
runtime's home, beside the per-name settings directories, so the name given with `--cli_dir_name` does not matter to
it; a signed-out `agy acp` answers `session/new` with the JSON-RPC error `-32000`, "Authentication required". The
`duq` program is built without cgo, so the program taken out of the image runs on the host. A Telegram bot cannot
write to a user who has not pressed Start in it.

## Goals / Non-Goals

**Goals:** a developer installs Duq by one command; the same command upgrades; the pipeline proves on every push
that the command works; everything the command does beyond three checks is Go, written test first.

**Non-Goals:** what the proposal lists as deliberately absent.

## Decisions

### D-1. `install.sh`

A POSIX `sh` script of one function, called on its last line, so that a partly downloaded script does nothing.

```
DUQ_IMAGE  default ghcr.io/duq-ecosystem/duq:latest
DUQ_DIR    default /opt/duq
```

Steps: fail with `install: run as root` unless `id -u` is 0; fail with
`install: Docker with the Compose plugin is required` unless `docker compose version` succeeds; `docker pull` the
image; `mkdir -p` the directory; create a container of the image, `docker cp` `/usr/local/bin/duq` out of it to
`$DUQ_DIR/duq`, remove the container; `exec "$DUQ_DIR/duq" install --dir "$DUQ_DIR"` with `DUQ_IMAGE` exported and
standard input taken from `/dev/tty` when the script's own standard input is not a terminal and `/dev/tty` can be
opened. The README command is
`curl -fsSL https://raw.githubusercontent.com/duq-ecosystem/duq/master/install.sh | sudo sh`.

### D-2. Embedded files

`embed.go` in the repository root, package `duq`, embeds `compose.yaml` and `.env.example` and exports them as two
strings. It is the only file of that package. A-3 gains: the root package imports the standard library only;
`internal/install` may import it.

### D-3. `duq install`

`duq install --dir <absolute path>` (the flag is required) calls `internal/install`:

```go
type Options struct {
    Dir    string
    In     io.Reader // answers; a terminal or a pipe
    Out    io.Writer // questions and progress
    Err    io.Writer
    Env    func(string) (string, bool) // the environment
    Home   string                      // home directory of the installing user
}
func Run(ctx context.Context, o Options) error
```

`internal/install` imports the root package, `internal/engine`, `internal/engine/registry` and
`internal/channel/telegram`; A-3 lists it as a composition helper of `cmd/duq`. Steps, in order:

1. Write `<Dir>/compose.yaml` from the embedded text.
2. Read `<Dir>/.env` if it exists. Build the new `.env` from the lines of `.env.example`: a comment line is copied;
   a `KEY=value` line gets the value by the order of preference of the spec. What the installer finds out:
   - `DUQ_POSTGRES_PASSWORD`: 16 bytes of `crypto/rand` in hexadecimal.
   - `DUQ_TELEGRAM_BOT_TOKEN`: question `Telegram bot token (create a bot with @BotFather): `, checked with
     `getMe`; refused: `Telegram refused this token.` and the question again.
   - `DUQ_TELEGRAM_OWNER_ID`: prints `Open https://t.me/<bot username> and press Start.`; `telegram.FirstSender`
     waits by long polling for the first private message and confirms it to Telegram, so the core never sees it;
     prints `Owner: <first name> (<id>)`; question `Is this you? [y/n]: `; `n` waits for the next sender.
   - `DUQ_ENGINE`: one line `<n>) <name>` per `registry.Names()`, question `Engine [1-<n>]: `; anything else asks
     again.
   - `DUQ_ENGINE_MODEL`: `Adapter.Setup.Model`.
   - `DUQ_ENGINE_RUNTIME`: when the value so far names no executable file: run `Adapter.Setup.Install` with
     `sh -c`, the installer's streams and `HOME=<Home>`; the value is `Adapter.Setup.Executable` joined to `Home`;
     no executable file there afterwards is the error `the runtime installer left no executable at <path>`.
   - `DUQ_IMAGE`: the environment gives it (D-1); it is the one variable for which the environment is preferred to
     an existing `.env`, so that a second run upgrades.
   `.env.example` gains `COMPOSE_PROJECT_NAME=duq`, so that the project name of an installation is written down and
   an existing installation keeps its own.
   Write `.env` with the mode `0600`, replacing the old file by rename.
3. Sign-in: `docker compose run --rm --no-deps duq login --status`; on exit status 1,
   `docker compose run --rm --no-deps duq login`. `-T` is added to both when `In` is not a terminal
   (`golang.org/x/term`).
4. `docker compose up -d --wait`.
5. `docker compose cp duq:/usr/local/bin/duq-node <Dir>/duq-node`; `<Dir>/duq-node install --env-file <Dir>/.env`.
6. Print `Duq is installed. It has written to you in Telegram.`

Every `docker compose` call runs in `Dir` with `--project-directory <Dir>`. A command that exits with a non-zero
status ends `Run` with `<command>: <error>`; its output has gone to `Out` and `Err` as it ran.

### D-4. The engine port

```go
var ErrSignedOut = errors.New("the engine is signed out; run the install command on the server again.")

type Setup struct {
    Model      string // the model the installer writes
    Install    string // shell command of the vendor's installer of the runtime
    Executable string // path of the installed executable, relative to the home directory
}
type Adapter struct {
    New      func(Config) (Engine, error)
    Login    func(ctx context.Context, cfg Config, stdio Stdio) error
    SignedIn func(ctx context.Context, cfg Config) (bool, error)
    Setup    Setup
}
```

Antigravity: `Setup{Model: "gemini-4-neon-high", Install: "curl -fsSL https://antigravity.google/cli/install.sh | bash", Executable: ".local/bin/agy"}`;
`SignedIn` runs `<Command> login --status` with the adapter's environment: exit 0 is true, exit 1 is false, anything
else is the error. A `session/new` or `session/load` answered with the code `-32000` makes `Step` stop the runtime
process and return `ErrSignedOut`, so the next step starts a process that reads the sign-in again.
`duq login --status` calls `SignedIn` and exits with 0 or 1.

`telegram.Username(ctx, token, apiURL) (string, error)` returns the bot's user name by `getMe`, or
`telegram.ErrTokenRefused`; a token of a wrong form is refused the same way. An answer to `Is this you?` other than
`y` or `n` asks again.

### D-5. The channel port and the greeting

`channel.Channel` gains `Owner() string`, the address of the owner (four methods). Telegram returns the owner
identifier in decimal. `telegram.FirstSender(ctx, token, apiURL, pollTimeout) (id int64, firstName string, err error)`
serves D-3.

`(*Agent).Start` ends with the greeting: for every channel without an `owner.greeted` event in the journal, in the
order of the channel names, `Send(ctx, ch.Owner(), greeting)`; on success append `owner.greeted` (no turn, data
`{"channel"}`); on failure write the log line `send failed` and go on. The fold records `owner.greeted` per channel.

### D-6. Doubles

- **Engine double:** `login --status` exits with 0 when its sign-in file exists, otherwise 1. Its `acp` answers
  `session/new` and `session/load` with the error `-32000` while the file is absent. Every existing harness signs
  the double in before its first step by running the double's `login` with the harness's engine directory.
- **Docker double** (`test/doubles/docker`): a program named `docker` that appends its arguments, one call per
  line, to the file named by `DOCKER_DOUBLE_LOG`, and exits with the status that file `DOCKER_DOUBLE_FAIL` names for
  a call whose arguments contain the given text; `compose cp` creates the destination file as an executable copy of
  the node double named by `DOCKER_DOUBLE_NODE`; `compose run … login --status` and `login` are passed to the engine
  double named by `DOCKER_DOUBLE_ENGINE`.
- **Curl double** (`test/doubles/curl`): a program named `curl` that prints a shell script which copies the engine
  double to `$HOME/.local/bin/agy`, or, when `CURL_DOUBLE_EMPTY` is set, a script that does nothing.
- The node program in the installer tests is a script that records its arguments.
- The tests of `duq install` are end-to-end tests in `test/e2e`: the built `duq`, a `PATH` that starts with the
  doubles, the Telegram double, a pipe as standard input.

### D-7. The pipeline

In the job `check`, after the tests: push the image under the commit hash; then the step `Install`:
`sudo env "PATH=$PATH" "DUQ_IMAGE=<image of the commit>" go test -tags install -count=1 -v ./test/install`, the test `TestInstallScriptInstallsDuqOnACleanMachine`,
which runs `install.sh` with `DUQ_IMAGE` of the commit, `DUQ_DIR` in a temporary directory, the Telegram double on
the Docker bridge address, the bot token and owner of the double, and `DUQ_ENGINE_RUNTIME` naming the static engine
double, signed out, so that the installer signs it in; then it asserts what the pipeline scenario states. Only after
that step the image is tagged and pushed as `latest`. The build tag keeps the test out of `go test ./...`, because
it installs a system service. The scenario check counts a scenario whose title starts with `Pipeline:` as executed
by the pipeline, as today.

### D-8. Documents

- `README.md`: prerequisites (a Linux machine with Docker and the Compose plugin; a bot token of `@BotFather`); the
  one command; what it asks; "run it again to upgrade"; the two `curl` checks; development commands move under a
  heading `Development`.
- `AGENTS.md`: the setup-step boundary reads "Add a setup step beyond the install command of `README.md` and the
  questions it asks"; the table gains `install.sh`, `embed.go`, `internal/install`, `test/install`, the new doubles.
- `docs/architecture.md` A-9: "A machine is set up and upgraded by `install.sh`, which runs `duq install`;
  production is deployed by the fixed commands of `deploy/deploy.sh`"; A-3 as in D-2 and D-3.
- `docs/capabilities.md`: the ordered row `install`, order 3, `in-progress`; `telemetry` stays unordered.

## Risks / Trade-offs

- [The vendor changes its installer's address or the place of the executable] → The installer fails with the
  missing path; one constant in the adapter changes. The pipeline cannot see it, since it uses the double.
- [The pipeline machine differs from a user's server] → It is a clean Ubuntu with Docker and systemd, the most
  common case; other systems are not promised.
- [`curl | sudo sh` runs code from the network as root] → The usual way of such installers; the script is short, in
  the repository, and does nothing until fully downloaded.
- [Production was set up by hand and by `deploy.sh`] → The production check runs `install.sh` over it once; its
  `.env` values are kept.

## Migration Plan

1. Push; the pipeline runs the install step and deploys.
2. On the production server run the README command once: it keeps `.env`, signs the engine in on the terminal, and
   restarts nothing that is healthy. Duq greets its owner.
3. Run the production scenarios of `architecture` and archive both changes.
