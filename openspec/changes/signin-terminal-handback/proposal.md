## Why

On the production installation, after the Claude CLI's `setup-token` had finished and the installer had ended well,
the shell prompt held `61;1;21;22c`: the tail of a terminal's reply to a Primary Device Attributes query
(`ESC [ ? 61;1;21;22 c`) that nobody read.

The sign-in of the engine `claude` (`signin-native-screens`) runs the CLI on a pseudo-terminal and copies what the
owner's terminal sends into it. That copy is a goroutine blocked in a read of the owner's terminal, and nothing stops it
when the CLI exits: it outlives the sign-in and takes the first input that arrives afterwards, which is meant for the
terminal's next reader, then drops it on the closed pseudo-terminal. Measured with the real CLI (2.1.335) on a
pseudo-terminal whose terminal answers queries: the CLI queries the terminal only when it starts (`OSC 11`, DA1,
XTVERSION, the kitty keyboard flags, `OSC 7501`, DA1) and sends no query when it exits; after it exited, the left-over
copy read the reply to the DA1 query that Duq's own screen of the check sends when its step ends, and that screen then
waited forever for a reply it never got.

## What Changes

- **The copy of the owner's input stops when the CLI exits.** `duq login` with the engine `claude` reads the owner's
  terminal through a cancellable reader (`github.com/muesli/cancelreader`, already in the module graph under
  `charm.land/bubbletea/v2`, now a direct dependency allowed in the adapter's import rule of `.golangci.yaml`). Once the CLI's output has ended, the copy is cancelled and waited
  for, before the pseudo-terminal is closed and the owner's terminal is restored; no read of the owner's terminal
  outlives the sign-in. What the terminal sends from then on, a late reply among it, is its next reader's.
- **A test of the hand-back.** A unit test runs a program on the pass-through that queries the terminal and exits; the
  test, as the owner's terminal, answers only after the sign-in returned, and requires that the next reader of the
  terminal reads the whole reply.

## What is stored

Nothing. No table, column, variable or file of an installation changes.

## Deliberately absent

- A drain of replies still owed to the CLI when it exits (a query of Duq's own as a sentinel, read until its answer).
  The CLI queries only when it starts, minutes before a sign-in ends, so no reply is owed at its exit in a sign-in the
  owner completes. A CLI that exits within one round trip of its start does leave its replies to the next reader; a
  drain for that case needs a limit for a terminal that never answers, which is the owner's decision and is not part of
  this change.
- A change of the Antigravity sign-in: `agy login --no-browser` gets the owner's terminal as its own standard streams,
  Duq reads nothing of it, and the CLI (measured: plain lines) sends no terminal query.
- A change of Duq's own screen (`internal/install/screen`): the styled dialogue's library reads the replies to its own
  queries before it returns.
