# Proposal

## Why

An audit found places where the core, the engine adapters, the installer and the pipeline hide a failure or claim
something they did not check: a Telegram that could not be asked at start, a greeting, an answer or a fixed reply that
could not be sent, a reply without token counts, a pasted Claude token, an error of `duq login --status` taken for
"signed out", a closing line of the installer that states a delivery it never saw, and a published image that a test
built as a side effect. Each one fails fast from now on, or states only what was checked.

## What Changes

- **Telegram at start.** Any failure of `getMe` at start, not only a rejected token, stops the core with
  `duq: <error>` and exit code 1.
- **Greeting.** A greeting that could not be sent stops the start with the error. `owner.greeted` is journaled only
  after a delivery, so the next start greets again.
- **Answers.** An answer that could not be sent ends the core with the error (the container restarts). The turn keeps
  its `turn.finished` without `answer.delivered`; the runner already delivers such a turn first after a start, from
  what the journal holds.
- **Fixed reply.** A failed send of `Only text messages are supported.` ends the receiving with the error, so the update
  is not confirmed and Telegram delivers it again after the restart.
- **Usage.** A reply of the `claude` or `native` engine that reports no token counts fails the step with
  `the engine reported no usage.`, as the `antigravity` engine already did; the error is one, `engine.ErrNoUsage`.
- **Claude sign-in.** `duq login` with the engine `claude` checks a pasted token by one step of the adapter with it
  before it keeps it. A token the CLI refuses prints `Claude refused this token.` and is asked again; any other failure
  of the check ends the sign-in with its error.
- **Login status.** `duq login --status` exits with 0 when signed in, 1 when not, and 2 with `duq: <error>` when it
  cannot tell. The installer runs the sign-in only on 1 and fails on any other non-zero status.
- **Installer.** The closing line is `Duq is installed.`
- **Pipeline.** A step builds the image of the commit before the tests; the stack test uses that image and builds
  none; the pushed image is the one that step built.

What is stored: nothing new. No table, column, event type, variable or file is added.

Deliberately absent: any retry, timer, queue or redelivery table; any degraded start without Telegram; any change of
the polling backoff, of the model levels, of the node, or of the ports without an adapter.
