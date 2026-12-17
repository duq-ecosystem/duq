# Design

## D-1. The cause

`onTerminal` (`internal/engine/claude/signin.go`) started `go io.Copy(terminal, in)`: a goroutine blocked in `read(2)`
on the owner's terminal. A blocking read of a terminal cannot be interrupted, so the goroutine stayed after the CLI
exited and `onTerminal` returned. Its next read took whatever the owner's terminal sent next, and its write to the
closed pseudo-terminal failed and dropped it.

Measured on a pseudo-terminal with the real CLI 2.1.335 and a terminal that answers DA1 and `OSC 11` 150 ms after a
query:

- The CLI's queries: `OSC 11 ?` and DA1 when it starts, then XTVERSION, `CSI ? u`, `OSC 7501 ?` and DA1. None when it
  exits (`setup-token` unmounts its screen and exits; its exit writes only mode resets).
- After the CLI exited, the left-over copy read `ESC [ ? 61;1;21;22 c`, the reply to the DA1 query the check's styled
  step sends when it ends (to read the replies of its own queries before it returns). That step, whose reader had been
  woken for those bytes, then blocked in its read with nothing left to read.

## D-2. The mechanism

The owner's terminal is read through `cancelreader.NewReader(in)` (`github.com/muesli/cancelreader` v0.2.2, epoll on
Linux). When the copy of the CLI's output ends (the pseudo-terminal's read fails with EIO, the CLI has exited), the
reader is cancelled and the copy is waited for; only then is the CLI waited for, the pseudo-terminal closed and the
owner's terminal restored. The same happens on the path that kills the CLI after an unexpected read error.

The copy ends with `cancelreader.ErrCanceled`, or with EIO when it wrote to the pseudo-terminal after the CLI exited
(those bytes were typed to the exited CLI). Any other error of the copy is returned.

No timer, limit or pause is involved: the copy ends on the event of the CLI's exit.

## D-3. The test

`TestTheTerminalsLateReplyReachesTheNextReader` opens a pseudo-terminal pair as the owner's terminal and runs
`sh -c "printf '\033[c'"` through `onTerminal`. The test reads the owner's side until the query appears, and once
`onTerminal` has returned it writes the reply, then reads the terminal in raw mode as its next reader and requires the
whole reply. Before the change the left-over copy takes the reply and the read never returns (the test times out);
after it, the read returns the reply.
