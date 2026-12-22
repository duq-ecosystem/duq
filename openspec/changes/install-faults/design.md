## Context

Each defect was read on `origin/master` at the commit this change starts from and reproduced on Docker 29.10.1
with Docker Compose v2.40.3.

**The project.** `deploy/.env.example:3` holds `COMPOSE_PROJECT_NAME=duq`. `configuration.value`
(`internal/install/config.go:81`) gives a variable that neither the existing `.env`, the environment nor the
installer names the value of `.env.example`, and `configuration.text` writes it into `.env`. Every command of the
stack is `docker compose --project-directory <dir> …` (`internal/install/compose/compose.go:60` and `:89`), which
reads the name from that `.env`. Docker Compose knows a project by the label `com.docker.compose.project` of its
containers and by nothing else. Reproduced: a project `p` started from a directory `a` with the services
`postgres` and `other`; `docker compose --project-directory b up -d` in a directory `b` whose `.env` names `p` and
whose `compose.yaml` holds another `postgres` printed `Container p-postgres-1 Recreate` and
`Found orphan containers ([p-other-1])`, and `docker compose ls --all --format json` then named both configuration
files for `p`. `docker compose --project-directory <an empty directory> ls --all --quiet` printed the names of the
projects, one a line, and needed no `compose.yaml`.

**The size.** `screen.Measure` (`internal/install/screen/screen.go:43`) calls `term.GetSize` once; `duq pair`
(`cmd/duq/pair.go:47`) and `duq login` (`cmd/duq/login.go:45`) call it in the container that `Stack.Dialogue` starts
by `docker compose run --rm -e TERM` (`compose.go:77`, `:85`). Reproduced on a terminal of 50 rows and 190
columns: `docker compose run --rm <service> sh -c 'stty size; sleep 0.3; stty size'` printed no size first and
`50 190` second in 3 runs of 5; `docker run --rm -t` printed `50 190` in 3 of 3. The Docker CLI sets the size
when it creates the container (`github.com/docker/cli` v29.10.1, `cli/command/container/create.go:327`,
`hostConfig.ConsoleSize`); Docker Compose's `run` sizes the terminal after the start.

What reads the size `Measure` returns: `Styled.program` gives it to Bubble Tea as `tea.WithWindowSize`
(`styled.go:72`), and `Styled.qrCode` compares it with the room the QR code needs (`styled.go:231`). On a terminal
Bubble Tea does not use the first: it reads the size itself when a program starts, and follows `SIGWINCH`, sending
the program a `tea.WindowSizeMsg` each time (`github.com/duq-ecosystem/bubbletea/v2`, the `replace` of `go.mod`:
`tea.go`, the block `Get the initial window size` and `handleResize`; `tty.go`, `checkResize`; `signals_unix.go`,
`listenForResize`); the resize is followed whether or not the program handles signals (`tea.WithoutSignalHandler`).
So the QR code is the one thing of Duq's screen that a size of 0 by 0 changes: `Link` prints it outside any program,
by the size read once, and leaves it out.

This is the author's reading of the plan's line `under docker compose run the terminal is 0×0 at the start`: the
line names the cause that was found when the reader of the Claude CLI's screen failed, and that reader was removed
by `claude-token-question`.

`origin/pipeline-trust` was read: it takes every variable `DUQ_*` and `COMPOSE_*` out of the environment of the
programs the installer starts (`machineEnvironment`, its `cmd/duq/install.go`) and replaces the two files of the
configuration after the checks; it does not read the projects of the machine and does not touch the command line
of a dialogue. Nothing here contradicts it: the installer still reads `COMPOSE_PROJECT_NAME` of its own
environment through `Options.Env`.

## Structure

No package, port, table, secret, variable or library is added.

| Package | What changes | Decision |
|---|---|---|
| `internal/install` | One function, called where the installer has read the configuration of the install directory and found no `.env`: it reads the names of the machine's projects through `Stack.Compose` in a step of the screen and refuses a name that is taken. The function and the constant of the name of the variable `COMPOSE_PROJECT_NAME` are the file `project.go` | D-1 |
| `internal/install/screen` | `Measure` reads no size. The screen of the pairing has one method, `Pair`, in place of `Link` and `Wait`: the styled one prints the prompt, the link and the hint, then runs the wait's program, whose view draws the QR code above the wait's line for the size of the last `tea.WindowSizeMsg`; the plain one prints the line of the link and waits as before | D-2 |
| `cmd/duq` | `duq pair` calls `Pair` | D-2 |

Imports: only of the standard library, which every rule of these packages allows: `internal/install` gains
`bytes` and `strings`. No rule of `.golangci.yaml` changes.

Ports: `install.Stack` keeps its four methods (`Compose`, `InCore`, `Status`, `Dialogue`); the list of the
projects is asked through `Compose(ctx, []string{"ls", "--all", "--quiet"}, stdout, stderr)`. `install.Screen` is
unchanged: the reading is one `Step`, titled `Compose project`.

Stored: nothing.

Configuration: no variable is added. `COMPOSE_PROJECT_NAME` is read as every variable of `.env` is: the existing
`.env`, the installer's environment, `.env.example`.

Libraries, all already in `go.mod`: `charm.land/bubbletea/v2` (`tea.WindowSizeMsg`, sent at the start of a program
and at every `SIGWINCH`). Docker Compose: `ls` with `--all`, which lists the stopped projects too, and `--quiet`,
which prints the names only (<https://docs.docker.com/reference/cli/docker/compose/ls/>); how a project is named
(<https://docs.docker.com/compose/how-tos/project-name/>).

## Decisions

- **D-1 A new installation is refused a name the machine has.** The place is where the installer has read the
  `.env` of the install directory and learned that there is none (`installed` returning `fs.ErrNotExist`, today
  in `configure`), after the configuration is built of the environment and `.env.example`, and before the first
  question. There the installer runs one step of the screen, `Compose project`, which asks the stack for
  `ls --all --quiet`, splits its standard output into lines, and returns the error
  `COMPOSE_PROJECT_NAME: the Compose project <name> already exists on this machine, and without its .env the keys
  of its installation are lost; run the install command with COMPOSE_PROJECT_NAME set to another name` when one line is the name the configuration gives
  `COMPOSE_PROJECT_NAME`. The comparison is of whole names. A failure of the command is the step's failure, shown
  with what the command printed, as for every step.

  Why a directory without `.env` is the whole rule: the installer writes `.env` before it runs the first command
  of a stack, so in a directory without it the installer has started nothing, and a project of that name is
  somebody else's; in a directory with it, a project of the name it holds was started by the installer, or by an
  owner who wrote the file. An installation that was stopped between its `.env` and its start goes on at the next
  run, as today.

  The owner gives another name as every value is given, in the environment of the install command; `sudo` passes
  `NAME=value` written before `sh`. The name is then kept in `.env`, and an upgrade needs nothing.

  *Rejected:* comparing the configuration file Docker Compose reports for the project with `<dir>/compose.yaml`
  at every run: more code, a parser of JSON, and it would refuse an installation whose project was already joined
  by another stack, which only its owner can take apart. *Rejected:* a name the installer picks when the default
  is taken, a silent default. *Rejected:* another default name, or the name of the directory: the collision moves,
  and the directory `/opt/duq` gives `duq` again.

- **D-2 The QR code is drawn by the wait, for the size Bubble Tea tells it.** The pairing's screen has one method,
  `Pair(ctx, prompt, link, title, run)`. The styled one prints the prompt, the link and the hint as `Link` did, then
  runs the wait's program as `Wait` did; that program keeps the width and the height of the last `tea.WindowSizeMsg`
  it was sent, and its view is the QR code of the link, when the terminal shows colours and that size has room for
  it and the rest of the link, then an empty line, then the wait's line. Bubble Tea sends that message when the
  program starts and at every `SIGWINCH`, and the view is drawn again after it: a terminal that Docker Compose sizes
  after the start is sized while the program waits for the owner, and the QR code is drawn then. A terminal the owner
  resizes during the wait has its QR code drawn or left out by its new size. The view of the ended wait keeps the
  QR code above the returned line; an interrupted wait keeps it and leaves no line. The plain screen prints the line
  of the link and waits as before. `screen.Measure` no longer reads the size: on a terminal Bubble Tea ignores a
  size given by `tea.WithWindowSize` and reads its own, so the read was dead there. `Display` keeps `Cols` and `Rows`
  for an output that is no terminal, a test's screen in memory, where Bubble Tea sends them as the program's first
  `tea.WindowSizeMsg`; `Measure` leaves them zero.

  *Rejected:* `COLUMNS` and `LINES` given to the dialogue's container and read by `Measure` when the terminal reports
  no size: a second source of the size, read once, and a size the owner changes before the pairing is not followed.
  *Rejected:* waiting for `SIGWINCH` before the link is printed: a terminal that has no size (a pseudo-terminal
  nobody sized) never sends it, and the wait would need a time bound, a mechanism this change does not name.
  *Rejected:* `docker run` in place of `docker compose run`: it would rebuild the service's environment, networks and
  volumes by hand.

## Estimate of working lines

Lines of working Go without comments and blanks; the count before and after goes into the pull request.

| Decision | Added | Removed |
|---|---|---|
| D-1 the function, its call, the constant | 17 | 0 |
| D-2 `Pair`, the wait's view of the QR code by the window-size message | 49 | 30 |
| D-2 the call of `cmd/duq` | 1 | 4 |
| Total | 67 | 34 |

Tests: about 45 lines in `internal/install` (four cases over the stack in memory, which learns to answer `ls`),
25 in `internal/install/screen` (the wait's model told two sizes, and the tests of the link calling `Pair`), 70 in
`test/compose`.

## Risks

- A project whose containers were all removed and whose volumes remain is not listed, so a new installation under
  its name takes its volumes. Closing it needs a second reading, of the volumes, which this change does not name.
- An install directory that holds a `.env` of another program is read as an installation, as today.
- On a terminal that reports no size when the wait starts, Bubble Tea's first message carries `COLUMNS` and
  `LINES`, or 80 columns and 24 rows, until the terminal is sized: the QR code may be drawn or left out by that
  size for that moment.
- Bubble Tea reads the size when a program starts and subscribes to `SIGWINCH` after: a resize between the two is
  not followed until the next one; it is the library's, and this change does not work around it.
- A vendor's CLI started in the first moments of the container may draw its first frame for a terminal without a
  size. Whether the Claude CLI or the Antigravity CLI does so could not be established from the code of this
  repository; Duq draws nothing of that screen, and the white space a wrapped token brings is removed where the
  token is read (`engine-claude`).
- `install-address` and `pipeline-trust` rewrite files of `internal/install`: the executor reads the place named
  in D-1 whole, as it is after they are merged, and stops and reports when the installer no longer writes `.env`
  before its first command of the stack.
