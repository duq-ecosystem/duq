## Context

Three defects of `0.0.0.2`, found on the production server; their causes are in the proposal.

## Decisions

### D-1: The CLI's output reaches the terminal through a writer that stops at the token

`onTerminal` in `internal/engine/claude/signin.go` copies the pseudo-terminal's output into `io.MultiWriter(out,
screen)`. That is replaced by one writer, `untilToken`, that holds `out` and the `midterm` screen. Its `Write(p)`
writes `p` to the screen first; then, while the screen's rows joined end to end hold no `sk-ant-`, it writes `p` to
`out`. From the first `Write` after which they hold it, it writes to `out` only the control sequences of `p`: `ESC [` with its
parameter and intermediate bytes up to its final byte (`0x40`–`0x7E`), `ESC ]`, `ESC P`, `ESC X`, `ESC ^` and
`ESC _` up to `BEL` or `ESC \`, and any other `ESC` with its intermediate bytes (`0x20`–`0x2F`) and its final byte
(ECMA-48); every other byte is dropped. A sequence cut at the end of `p` is completed from the next
`Write` before it is written. The control sequences keep the terminal's modes (cursor, alternate screen) as the CLI
leaves them. After each `Write` the writer reads the token off the screen with `printedToken` and keeps the last whole
token read; `Login` takes that token, because the CLI 2.1.352 no longer leaves the token on its screen when it exits.
`printedToken` finds the last `sk-ant-` in the rows joined end to end, so that a row break inside the prefix does not
hide it, takes the token characters from there to the end of their run in that row, appends each following row whose
text, trimmed, is only token characters, and returns the result when it matches `tokenText` whole.

### D-2: `ErrUnreachable` in the engine port, `Unavailable` maps to it

`internal/engine/engine.go` gains `ErrUnreachable = errors.New("the engine is not reachable.")` beside the other
named errors. In `internal/engine/remote/remote.go`, `Client.Step` returns `engine.ErrUnreachable` when the error of
`Step` or of `Recv` has the gRPC status code `codes.Unavailable` (`status.Code(err)`), and the error as before
otherwise. The pipeline scenario is a unit test of the client against a `bufconn` listener whose server was stopped.

### D-3: `pairOwner` tells whether it paired

`pairOwner` returns whether it ran the pairing; `credentialAndOwner` passes that on to `Run`, which calls
`o.Screen.Done(closing, setup.Texts.Written)` when it paired and `o.Screen.Done(closing, "")` otherwise. The styled
screen prints no line for an empty note; the plain screen prints no note at all, as today. The unit test calls the
function that chooses the note.

### D-4: The runtime's service is removed for an engine without a runtime

`docker compose up -d` and `up --remove-orphans` leave running the container of a service whose profile is no longer
active, so switching from `claude` or `antigravity` back to `native` left `engine` running. The step `Starting Duq`
of `internal/install/install.go` runs, for an engine adapter without a runtime, first
`docker compose --project-directory <dir> --profile runtime rm --stop --force engine` and then `up -d --wait`; for an
adapter with a runtime, `up -d --wait` only. The commands of the step are returned by a function of the engine's name,
which the unit test calls for every registered adapter.

### D-5: Versions `0.0.0.3` and `0.0.0.4`

`internal/version/VERSION` is `0.0.0.3`; `internal/version/notes/0.0.0.3.md` says, to the owner, that the Claude
sign-in no longer shows its token, that a stopped engine is named in plain words, and that a repeated install no
longer claims to have written. `0.0.0.4` says that the sign-in finds its token on a terminal of any width and with the CLI that clears it before it exits.
