## Context

`internal/install` asks its questions with `fmt.Fprint` and a line reader, lists the engines by number, and runs the
runtime installer and every `docker compose` command on its own standard streams. `duq pair`, `duq login` and the
adapters' sign-ins run in the core's container on the installer's terminal (`docker compose run`). The deployment
(`deploy/deploy.sh`) and the end-to-end tests run the installer without a terminal; their output is fixed by the specs
and the tests.

## Decisions

### D-1. Libraries

The Charm stack, at its latest stable versions: `charm.land/huh/v2` for the questions (`huh.Input`, `huh.Select`),
`charm.land/bubbletea/v2` with the spinner of `charm.land/bubbles/v2` for a step, `charm.land/lipgloss/v2` for the
styles, and `github.com/charmbracelet/colorprofile`, lipgloss' own colour detection, for the lines printed outside a
program. The modules `github.com/charmbracelet/huh` and `github.com/charmbracelet/lipgloss` are deprecated by their
authors in favour of these paths. `.golangci.yaml` allows the five modules only in `internal/install/screen`.

### D-2. The screen

`internal/install/screen` declares the interface `Screen`:

- `Header() error`
- `Step(ctx, title, run func(ctx, stdout, stderr io.Writer) error) error`
- `Choose(ctx, question string, options []Option) (string, error)`, `Option{Name, Description}`, returns a name
- `Ask(ctx, Question, Check) (string, error)`, `Question{Title, Description, Prompt}`; `Check(ctx, answer)` returns a
  problem, which asks again and shows it, or an error, which ends the question
- `Done(title, note string) error`

and `ErrInterrupted`, which every method returns when the owner pressed Ctrl-C inside it. `screen.For(stdin, stdout)`
returns the styled screen when both are terminals (`golang.org/x/term.IsTerminal`) and the plain one otherwise.
`install.Options` carries the screen; `cmd/duq` makes it and maps `screen.ErrInterrupted` to `duq: interrupted` with
the exit status 130.

### D-3. The plain screen

It prints what the installer prints today: `Header` and `Step` print nothing, and `Step` hands the installer's own
standard output and error to `run`. `Ask` prints `Prompt` and reads one line, prints the problem of `Check` as a line
and asks again, and ends with `no answer to the question "<prompt>"` at the end of the input. `Choose` prints
`<n>) <name>` for each option and asks `<question> [1-<n>]: ` until a number names one. `Done` prints its title. A
cancelled context ends a wait for an answer, as `ask` does today.

### D-4. The styled screen

- Colours, lipgloss ANSI 256: accent 214, success 42, failure 196, dim 245. Lines printed outside a program go through
  a `colorprofile.Writer` of the environment, so `NO_COLOR` and `TERM=dumb` drop the colours; bubbletea detects the
  same by itself.
- `Header`: the wordmark `Duq`, bold in the accent colour, then the dim line
  `Personal AI assistant. Setting up this server.` and an empty line.
- `Ask`: a `huh.Input` with the title and the description, the input visible, and `Validate` calling `Check`: a
  problem is the field's error, shown under it, and the field stays; an error of `Check` is kept, the field is let
  through, and `Ask` returns the error.
- `Choose`: a `huh.Select` titled with the question; each option reads `<name> — <description>`; arrows move, Enter
  chooses.
- A huh theme from `huh.ThemeBase` with the accent colour for titles, the selector and the cursor, dim descriptions,
  and the failure colour for errors.
- `Step`: one bubbletea program on the terminal. Its view is the spinner and the title while `run` runs with a
  buffer for both streams, then `✓ <title>`, or `✗ <title>` followed by the buffer. Ctrl-C ends the program, cancels
  the context of `run`, waits for `run` to return, and returns `ErrInterrupted`.
- The spinner: the frames `🦆   `, ` 🦆  `, `  🦆 `, `   🦆`, `  🦆 `, ` 🦆  ` at 120 ms; when colorprofile detects the
  profile `Ascii` or `NoTTY`, the braille `spinner.Dot`.
- `Done`: `✓ <title>`, then the note dim.
- `huh.ErrUserAborted` becomes `ErrInterrupted`; bubbletea restores the terminal when its program ends.

### D-5. The installer through the screen

The order and the skipping rules do not change. `Run` shows the header; the token is an `Ask` (`Telegram bot token`,
`Create a bot with @BotFather and paste its token.`, the plain prompt of today, and the check of today with
`Telegram refused this token.` as the problem); the engine is a `Choose` over the registered adapters and their
`Setup.Description`. Steps:

| Title | What runs | Shown when |
|---|---|---|
| `Engine runtime` | the vendor's installer | the runtime is installed |
| `Database and bus` | `duq pair --status` in the core's container, whose start brings Postgres and NATS up | always |
| `Starting Duq` | `docker compose up -d --wait` | always |
| `Node` | the copy of `duq-node` and `duq-node install` | always |

`duq pair`, `duq login --status` and `duq login` run outside steps on the installer's terminal, as today, with
`docker compose --progress quiet`: Compose prints no progress lines, and their own output passes through. The status
commands run with `-T` (no terminal) always. The closing is `Done("Duq is installed.", "It has written to you in
Telegram.")`.

### D-6. Engine descriptions

`engine.Setup` gains `Description`, one line that names the runtime and what the owner signs in with. The adapters:
`Google Antigravity CLI, your Google account`, `Claude Code CLI, your Claude subscription`,
`any OpenAI-compatible provider, an API key`. The installer names no adapter (`A-11`).

### D-7. Pairing line and install script

`duq pair` shows its dialogue through the same package `screen`, by the screen's methods `Link` and `Wait`: plain
lines `Open this link in Telegram: <link>` and `Owner: <name>` without a terminal, and with one the link on its own
line in the accent colour, the duck beside `Waiting for you in Telegram`, then `✓ Owner: <name>`. No protocol between
the installer and the container is needed: the container has the installer's terminal, of the installer's kind
(`docker compose run -e TERM`). A dialogue that ends with the exit status 130 ends the installer as an interruption. `install.sh` runs `docker pull --quiet` with its output sent
to `/dev/null` and `docker cp --quiet`, which prints no progress on a terminal; their errors stay on standard error.

## Testing

- The plain screen: unit tests of the exact lines of `Ask`, `Choose`, `Step` and `Done`, and of an interrupted wait.
- The styled screen: unit tests on a real pseudo-terminal (`github.com/creack/pty`) whose screen is read with
  `github.com/vito/midterm`: arrow-down and Enter choose the second option; a refused answer shows the problem under
  the field and the next answer is taken; a failing step shows `✗` and its output; a step shows the spinner while it
  runs and `✓` after; Ctrl-C in a question and in a step returns `ErrInterrupted`.
- An end-to-end test runs `duq install` on a pseudo-terminal, reads the header and the token field, presses Ctrl-C and
  expects `duq: interrupted` and 130. The other end-to-end tests run without a terminal and stay as they are.

## Risks / Trade-offs

- A question's field disappears from the screen once it is answered (huh clears a finished form).
- `--progress quiet` needs a Docker Compose that knows it; the production server runs v5.8.0.
