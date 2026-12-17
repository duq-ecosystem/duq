## Context

`channel-setup` (merged, not archived) moved the engine's sign-in into a dialogue in the default channel led by the
core. The owner reversed it. `version-greeting` (merged after it) greets the owner from the runner when the start finds
the engine signed in or the sign-in loop signs it in. This change takes the sign-in back to the installer's terminal
and keeps `engine.Dialogue` as the one shape of every sign-in.

## Decisions

### D-1 The screen implements the dialogue

`screen.SignIn` has the two methods of `engine.Dialogue`, `Link(ctx, prompt, link)` and `Ask(ctx, question)`; the
screen package does not import the engine port, the composition root hands the value over. `Pairing.Link` takes the
context too, and both are the same method of the styled screen and of the plain one: one function draws every link
(the prompt, the link alone on its row as plain text in the accent colour, the two dim hint lines, the QR code by the
pairing's rule). `Ask` of the styled sign-in is the huh input of `Screen.Ask` with a check that refuses an empty answer
with `The answer is empty.`; the plain one asks `<question>: ` until a line is not empty. The sign-in wraps the screen
in a type of its own (`styledSignIn`, `plainSignIn`), because the screen's `Ask` of the installer takes a `Question` and
a `Check`.

### D-2 `duq login` runs one attempt

`duq login` reads the two sign-in limits, builds the adapter as before and calls `Adapter.Login` once with
`screen.ForSignIn(os.Stdin, os.Stdout)`. An error ends it with the status 1; `screen.ErrInterrupted`, or an interrupt,
with 130 (`duq: interrupted`). The installer runs it as at `454b4f4`: `docker compose run --rm -e TERM duq login` on a
terminal, `-T` without one, after `duq login --status` exited with 1, before `up -d --wait`.

### D-3 The core greets at its start

`agent.New` takes the default channel's name instead of `agent.Setup`. `Start` finds the owner's account in that
channel (or fails with `the owner has no account in the default channel <name>`) and puts the one signal on
`greeting`, a channel of capacity one; the runner greets on it once `Run` has opened the inbox, as before. Nothing
asks whether the engine is signed in: a signed-out engine fails the greeting's turn like any turn, with
`engine.ErrSignedOut`, whose text names the command to run on the server again.

### D-4 Removal

`git revert` of `channel-setup`, then the parts that stay put back: the three adapters' `Login(ctx, cfg, Dialogue)`
with the Antigravity and Claude screen readers and their contract tests, migration `0005`, `DUQ_DEFAULT_CHANNEL` in
`.env.example`, `compose.yaml` and the core. The table is dropped by migration `0006` (goose, as every migration). The
bus message is retired as the foundation spec says: its file is deleted and named under `breaking.ignore_only.
FILE_NO_DELETE` in `proto/buf.yaml`; the generated code goes with it.

### D-5 The link test

`internal/install/screen/wrap_test.go` draws each form of link (the pairing's start link, the 78-character link of the
Claude CLI, a long Google authorization link) through the sign-in's `Link` then its field, and through the pairing's
`Link` then its wait, on a pseudo-terminal (`github.com/creack/pty`) of 40, 80 and 120 columns read by the terminal
emulator `github.com/vito/midterm`, both already dependencies. While the field or the wait is shown it types a focus
out and a focus in, then ends it. It asserts that the output holds the link once as one run of characters; that the
rows under the prompt, joined, are the link, so the terminal wrapped it; that those rows are the same after the wait as
before it; and that no sequence turns on a mouse tracking mode or the alternate screen. The links are written in the
test, so it names no adapter; the adapters reach this function only through `engine.Dialogue`.

## Risks

- The owner's report of the desktop terminal is not reproduced: its cause lies outside Duq's output as captured. The
  scenario on production says what to look at.
