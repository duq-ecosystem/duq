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
Bubble Tea does not use the first: it reads the size itself when a program starts, takes `COLUMNS` and `LINES` of
the environment it is given for a dimension reported as zero, and follows `SIGWINCH`
(`github.com/duq-ecosystem/bubbletea/v2`, the `replace` of `go.mod`: `tea.go`, the block `Get the initial window
size`; `tty.go`, `fallbackDimensions` and `checkResize`; `signals_unix.go`, `listenForResize`). So the QR code is
the one thing of Duq's screen that a size of 0 by 0 changes: it is left out.

This is the author's reading of the plan's line `under docker compose run the terminal is 0×0 at the start`: the
line names the cause that was found when the reader of the Claude CLI's screen failed, and that reader was removed
by `claude-token-question`.

`origin/pipeline-trust` was read: it takes every variable `DUQ_*` and `COMPOSE_*` out of the environment of the
programs the installer starts (`machineEnvironment`, its `cmd/duq/install.go`) and replaces the two files of the
configuration after the checks; it does not read the projects of the machine and does not touch the command line
of a dialogue. Nothing here contradicts it: the installer still reads `COMPOSE_PROJECT_NAME` of its own
environment through `Options.Env`, and `COLUMNS` and `LINES` are given to the container by `-e NAME=value`, not
through the environment of Docker.

## Structure

No package, port, table, secret, variable or library is added.

| Package | What changes | Decision |
|---|---|---|
| `internal/install` | One function, called where the installer has read the configuration of the install directory and found no `.env`: it reads the names of the machine's projects through `Stack.Compose` in a step of the screen and refuses a name that is taken. The name of the variable `COMPOSE_PROJECT_NAME` becomes a constant beside the other names | D-1 |
| `internal/install/compose` | `Stack` holds the columns and the rows of the installer's terminal beside `Terminal`; the command line of a dialogue on a terminal gains `-e COLUMNS=<columns> -e LINES=<rows>` | D-2 |
| `internal/install/screen` | `Measure` takes a dimension the terminal reports as zero from `COLUMNS` or `LINES` of the environment it is given | D-2 |
| `cmd/duq` | The line that builds `compose.Stack` gives it the columns and the rows of the measured display | D-2 |

Imports: only of the standard library, which every rule of these packages allows: `internal/install` gains
`bytes` and `strings`, `internal/install/screen` `strconv` and `strings`, `internal/install/compose` `strconv`. No
rule of `.golangci.yaml` changes.

Ports: `install.Stack` keeps its four methods (`Compose`, `InCore`, `Status`, `Dialogue`); the list of the
projects is asked through `Compose(ctx, []string{"ls", "--all", "--quiet"}, stdout, stderr)`. `install.Screen` is
unchanged: the reading is one `Step`, titled `Compose project`.

Stored: nothing.

Configuration: no variable is added. `COMPOSE_PROJECT_NAME` is read as every variable of `.env` is: the existing
`.env`, the installer's environment, `.env.example`. `COLUMNS` and `LINES` are not variables of Duq's
configuration: they are the POSIX variables of a terminal's size, given to one container for one dialogue and
never written to `.env`.

Libraries, all already in `go.mod`: `golang.org/x/term` (`GetSize`), `charm.land/bubbletea/v2` (reads the same two
variables by itself, from the environment `tea.WithEnvironment` gives it). Docker Compose: `ls` with `--all`, which
lists the stopped projects too, and `--quiet`, which prints the names only
(<https://docs.docker.com/reference/cli/docker/compose/ls/>); how a project is named
(<https://docs.docker.com/compose/how-tos/project-name/>). `COLUMNS` and `LINES`: POSIX, Base Definitions, chapter
8 (<https://pubs.opengroup.org/onlinepubs/9799919799/basedefs/V1_chap08.html>). By hand: the reading of the two
variables in `Measure`, about eight lines; the function of Bubble Tea that does it is not exported.

## Decisions

- **D-1 A new installation is refused a name the machine has.** The place is where the installer has read the
  `.env` of the install directory and learned that there is none (`installed` returning `fs.ErrNotExist`, today
  in `configure`), after the configuration is built of the environment and `.env.example`, and before the first
  question. There the installer runs one step of the screen, `Compose project`, which asks the stack for
  `ls --all --quiet`, splits its standard output into lines, and returns the error
  `COMPOSE_PROJECT_NAME: the Compose project <name> already exists on this machine; run the install command with
  COMPOSE_PROJECT_NAME set to another name` when one line is the name the configuration gives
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

- **D-2 The dialogue's container is told the size, and the screen reads it as Bubble Tea does.** The installer
  measured its own terminal when it started (`screen.Measure` in `cmd/duq`); `compose.Stack` is built with that
  size. The command line of `Dialogue` on a terminal is
  `docker compose --project-directory <dir> --progress quiet run --rm -e TERM -e COLUMNS=<columns> -e LINES=<rows>
  <service> <command>`; without a terminal it stays `-T` and names neither. In the container `Measure` calls
  `term.GetSize` as today and replaces a zero dimension by the value of `COLUMNS` or `LINES` of the environment it
  is given when that value is a number above zero; a dimension the terminal reports is never replaced. The pure
  rule is one function of the columns, the rows and the environment, which the unit test calls. Bubble Tea's
  programs of the same screen read the same two variables by themselves for their first frame, and follow the
  terminal from then on.

  *Rejected:* waiting for `SIGWINCH` while the terminal reports no size: a terminal that has no size (a
  pseudo-terminal nobody sized) never sends it, and the wait would need a time bound, a mechanism this change
  does not name. *Rejected:* setting the size of the container's terminal from inside by `TIOCSWINSZ`: more code
  and a new import for the same picture on Duq's screen. *Rejected:* `docker run` in place of
  `docker compose run`: it would rebuild the service's environment, networks and volumes by hand.

## Estimate of working lines

Lines of working Go without comments and blanks; the count before and after goes into the pull request.

| Decision | Added | Removed |
|---|---|---|
| D-1 the function, its call, the constant | 17 | 0 |
| D-2 `compose.Stack` and the command line of a dialogue | 5 | 1 |
| D-2 `Measure` and the rule of a zero dimension | 11 | 1 |
| D-2 the line of `cmd/duq` | 1 | 1 |
| Total | 34 | 3 |

Tests: about 45 lines in `internal/install` (four cases over the stack in memory, which learns to answer `ls`),
12 in `internal/install/screen`, 12 in `internal/install/compose` (its first test file, of a function that starts
nothing), 35 in `test/compose`.

## Risks

- A project whose containers were all removed and whose volumes remain is not listed, so a new installation under
  its name takes its volumes. Closing it needs a second reading, of the volumes, which this change does not name.
- An install directory that holds a `.env` of another program is read as an installation, as today.
- The size given to the container is the one the installer measured when it started; a window the owner resized
  before the pairing draws the QR code, or leaves it out, by the earlier size. Bubble Tea's programs follow the
  terminal by themselves.
- A vendor's CLI started in the first moments of the container may draw its first frame for a terminal without a
  size. Whether the Claude CLI or the Antigravity CLI does so could not be established from the code of this
  repository; Duq draws nothing of that screen, and the white space a wrapped token brings is removed where the
  token is read (`engine-claude`).
- `install-address` and `pipeline-trust` rewrite files of `internal/install`: the executor reads the place named
  in D-1 whole, as it is after they are merged, and stops and reports when the installer no longer writes `.env`
  before its first command of the stack.
