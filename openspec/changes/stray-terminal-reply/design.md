# Design

## D-1. The cause

`styled.spin` (`internal/install/screen/styled.go`) ran `tea.NewProgram` with `tea.WithInput(s.in)`, the owner's
terminal. With an input, the library (`github.com/duq-ecosystem/bubbletea/v2`, pinned in `go.mod`):

- puts the terminal in raw mode and reads it;
- at the start writes `ESC [ ? 2026 $ p` and `ESC [ ? 2027 $ p` (`Program.Run`, when `shouldQuerySynchronizedOutput`
  holds for the environment) and, at the first frame, `ESC [ ? u` (`cursedRenderer.flush`), each noted as a query;
- at the end (`Program.shutdown`) calls `drainQueryReplies`, which, when a query was written within the last second
  (`queryReplyWindow`), writes `ESC [ c` and reads input until its reply, for at most `queryDrainTimeout` (500 ms).

A reply later than 500 ms stays in the terminal's input queue. After `Database and bus` the installer runs the
sign-in by `docker compose run` with a terminal of its own, which reads the queue and passes the reply into the
container's terminal, where the Claude CLI shows it as typed text.

## D-2. The mechanism

`spin` runs its program with:

- `tea.WithInput(nil)`. The library then writes no query (`Program.executeQuery` returns at once,
  `cursedRenderer.setNoInput(true)` skips the keyboard enhancements and their query, the image and notification checks
  are skipped), never calls `drainQueryReplies` with an input (it returns when `p.input` is nil), and does not put the
  terminal in raw mode. Nothing of the line is a query, so nothing of the terminal comes after it.
- `tea.WithoutSignalHandler()`. The terminal keeps its line discipline (`ISIG`), so Ctrl-C is the SIGINT the terminal
  sends to its foreground process group. The library's handler would end the program on its own; without it the SIGINT
  has one path: `signal.NotifyContext` of `untilInterrupted` (`cmd/duq/main.go`) and of `duq login` cancels the
  command's context.
- no `tea.WithContext`. The program ends when the line's command returns: the command runs on a context derived from
  the caller's, so the cancellation stops it, and the program returns once it has.

The model `step` holds the caller's `ctx.Done()`. When the command's result arrives after the context was cancelled,
the line is cleared (an empty view) instead of showing a mark, so `duq: interrupted` is printed on a line of its own.
`spin` then returns the context's error, which `untilInterrupted` turns into the exit status 130 with
`duq: interrupted`. The key `ctrl+c` of the model is removed: the program reads no key.

`cmd/duq/pair.go` no longer maps `screen.ErrInterrupted` after the wait: the wait cannot return it, and the context's
error already becomes `errInterrupted` in `untilInterrupted`.

No timer, limit, retry or new dependency is involved; `go.mod` is unchanged.

## D-3. What else the owner sees

A key typed while a line with the duck shows is echoed by the terminal and stays in its input queue for the next
reader, as in any program that does not read the terminal; before, the step read it and dropped it.

## D-4. The tests

- `TestALineWithTheDuckSendsTheTerminalNoQuery` (`internal/install/screen`): a step, a wait and a check run on a
  pseudo-terminal; what they drew holds none of `ESC [ ? 2026 $ p`, `ESC [ ? 2027 $ p`, `ESC [ ? u`, `ESC [ c`. Before
  the change it fails on each of the three, with `ESC [ ? 2026 $ p ESC [ ? 2027 $ p ESC [ c` drawn.
- `TestInterruptOfAStepStopsItsCommandAndReturnsTheInterrupt`, `TestInterruptOfAWaitStopsItAndReturnsTheInterrupt`
  and `TestWaitInterruptedByCtrlCLeavesTheCursorOnALineOfItsOwn` cancel the context, which is what the SIGINT of
  Ctrl-C does; a pseudo-terminal of the test process cannot send that process a SIGINT.
- `TestCtrlCAtTheDatabaseStepOfTheInstallerEndsIt` (`test/compose`): the real installer runs as a session leader whose
  controlling terminal is a pseudo-terminal, over an installation whose owner is known; at `Database and bus` the test
  types `\x03`, and the pseudo-terminal's line discipline sends the SIGINT. The installer ends with 130 and the screen
  shows `duq: interrupted` once, on a line of its own.

The delay of a link is not a pipeline test: it needs the real Claude CLI's sign-in screen, which needs the network to
the CLI's download, and a layer that delays a terminal. It is checked once by hand before the merge and on the
production installation.
