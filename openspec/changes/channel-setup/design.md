## Context

Today `duq install` runs, in order: the questions of `.env` (the bot token, the engine, the runtime's installation),
the pairing (`duq pair` in a one-off container; it long-polls Telegram itself), the sign-in (`duq login` in a one-off
container on the installer's terminal), the start of the stack, the node. The core starts only after the sign-in, so
nothing else polls the bot during the pairing and the sign-in. The sign-ins:

- `claude`: `claude setup-token` on a pseudo-terminal, read by `internal/engine/claude/signin.go` (a documented
  workaround with a contract test); the link and the code field are drawn by Duq's terminal screen.
- `native`: the API key read from the terminal by the adapter.
- `antigravity`: `agy login --no-browser` with the installer's terminal attached; Duq sees nothing of it.

What `agy login --no-browser` (Antigravity CLI 1.5.32) does on a pseudo-terminal, recorded on the development machine
with a fresh home directory: it prints, as plain lines without cursor movement,

```
Open this URL in a browser to sign in with Google:

  https://accounts.google.com/o/oauth2/auth?access_type=offline&client_id=…&redirect_uri=https%3A%2F%2Fantigravity.google%2Foauth-callback&response_type=code&scope=…&state=…

Paste the authorization code (or full callback URL) and press Enter:
```

and waits. A made-up code and a carriage return make it print a log line of its own and
`Error: token exchange failed: oauth2: "invalid_grant" "Malformed auth code."`, and exit. `agy login --help` documents
only `--no-browser` and `--status`; the ACP server's `authenticate` carries no link and no code
(https://agentclientprotocol.com/protocol/schema, `AuthenticateResponse` has only `_meta`). So the link and the code
are available only on the CLI's screen.

The Telegram Bot API documents that a bot can delete incoming messages in private chats sent less than 48 hours ago
(https://core.telegram.org/bots/api#deletemessage), and that an update is confirmed by a `getUpdates` with a higher
offset and kept for at most 24 hours (https://core.telegram.org/bots/api#getupdates).

## Goals / Non-Goals

**Goals:** one sign-in path for every engine, led by the core in the default channel; the terminal asks nothing after
the engine's choice; the owner's answers never become conversation; a restart during a sign-in loses nothing that
matters.

**Non-Goals:** choosing the default channel among several (change `channel-choice`); removing the existing names of
Telegram outside its adapter (same change); rich messages.

## Decisions

### D-1. The default channel

`deploy/.env.example`:

```
# Channel in which Duq leads the owner's setup and writes first: the first channel chosen at installation. It must be
# one the core runs and one that can lead a setup dialogue.
DUQ_DEFAULT_CHANNEL=telegram
```

The installer writes it as every variable (with one channel it asks nothing). `deploy/compose.yaml` passes it to the
core's container with `${DUQ_DEFAULT_CHANNEL:?}`. `cmd/duq` reads it in `config` and, right after it has built the
channels, picks the default channel by `setupChannel(channels, name)`:

- no channel of that name: `DUQ_DEFAULT_CHANNEL: no channel named "<name>" is run by the core`;
- a channel that does not implement `channel.Setup`: `DUQ_DEFAULT_CHANNEL: the channel <name> cannot lead the setup
  dialogue`.

Either ends the start with `duq: <error>` and the status 1, before the database is reached.

### D-2. The channel port

```go
type Inbound struct {
	ID, Sender, Address, Text string // as today
	// Message is the platform's identifier of the message within its address: what Delete takes.
	Message string
	// Sent is when the platform says the message was sent.
	Sent time.Time
}

// Setup is a channel that can lead the owner's setup dialogue: besides what every channel does, it deletes a message
// of the owner, so that a secret the owner sent does not stay in the chat.
type Setup interface {
	Channel
	// Delete deletes the message m that the channel handed over.
	Delete(ctx context.Context, m Inbound) error
}
```

Why these and nothing more: the dialogue sends with `Send`, receives with `Receive` (the core already receives every
message of the owner), and needs only to delete an answer and to know when it was sent (D-5). A platform that cannot
delete a message of its user cannot lead the setup and cannot be the default channel; e-mail is such a platform.

Telegram: `Message` is `message_id`, `Sent` is `date` (seconds); `Delete` calls `deleteMessage` with the chat of
`Address` and `message_id`. The adapter's `var _ channel.Setup = (*Channel)(nil)`.

### D-3. The engine port

```go
// Dialogue is where a sign-in talks to the owner. The core implements it in the owner's default channel.
type Dialogue interface {
	// Link shows the owner the link to open, after what the owner does with it.
	Link(ctx context.Context, prompt, link string) error
	// Ask asks the owner for a value and returns it without the spaces around it, never empty. The owner's message
	// is deleted as soon as it is taken.
	Ask(ctx context.Context, question string) (string, error)
}

type Adapter struct {
	New      func(Config) (Engine, error)
	// Login runs one attempt of the sign-in through the dialogue. An attempt the runtime or the provider refused
	// ends with an error that says so.
	Login    func(ctx context.Context, cfg Config, d Dialogue) error
	SignedIn func(ctx context.Context, cfg Config) (bool, error)
	Credentials bool
	Setup       Setup // without the field Link
}
```

`Stdio`, `Screen` and `Setup.Link` are removed. The outcome is not a step: the core reports it (D-6). The port also
declares the store of D-5 and the progress of D-7:

```go
// Question is one question a sign-in asked the owner.
type Question struct {
	ID    int64
	Asked time.Time
}

// Questions keeps the questions sign-ins asked the owner and when their answers were taken.
type Questions interface {
	// Open records a question asked now.
	Open(ctx context.Context) (Question, error)
	// Answer records that the answer of the question was taken now.
	Answer(ctx context.Context, id int64) error
	// CloseOpen records that every question without an answer was answered now: their sign-ins are gone.
	CloseOpen(ctx context.Context) error
	// Covers reports whether a message sent at t was sent while a question waited for its answer.
	Covers(ctx context.Context, t time.Time) (bool, error)
}

// Progress tells whoever follows a sign-in what it is doing.
type Progress interface {
	Report(ctx context.Context, p Step) error
}

// Step is one step of a sign-in as the follower sees it.
type Step struct {
	Text    string
	Outcome Outcome // OutcomeNone, OutcomeSignedIn, OutcomeFailed
}
```

`ErrSignedOut` becomes `the engine is signed out.`: the owner no longer runs anything on the server.

The adapters:

- `claude`: `Login` starts `claude setup-token` with `begin`, `d.Link(ctx, "Open this link to sign in to Claude",
  link)`, `d.Ask(ctx, "Paste the code from the page.")`, types the code, reads the token, checks it, keeps it. The
  pseudo-terminal no longer takes the size of the owner's terminal, which no longer exists: it has the fixed size
  `screenRows` × `screenColumns`, 50 × 200, constants of `signin.go` next to the other facts of the CLI's screen,
  wide enough for the link and the token on one row; a narrower screen is still read (`printedToken`).
  `errNoTerminal` and the requirement of a terminal go.
- `native`: `Login` asks `d.Ask(ctx, "Send the API key of the model provider.")`, checks it with `GET <URL>/models`,
  keeps an accepted key; a refused key ends the attempt with `the provider refused this key`. The terminal reader goes.
  No workaround.
- `antigravity`: D-4.

### D-4. The Antigravity sign-in, a workaround inside its adapter

`internal/engine/antigravity/signin.go`, with a comment at its top as in the Claude adapter: it is a workaround;
`agy login` has no machine-readable mode (its `--help`, the ACP schema); what breaks when the CLI shows its link,
prompt or refusal differently (the sign-in stops at a limit with `the output of the installed Antigravity CLI is not
what Duq expects`); which test detects it; it goes when the CLI offers a machine-readable sign-in.

1. `begin` starts `<runtime> login --no-browser` with the engine's environment (`command`) on a new pseudo-terminal of
   `screenRows` × `screenColumns` (50 × 200) and keeps what it writes, with the same mechanism as the Claude adapter
   (`changed`, `ended`, the injected `after`). The CLI writes plain lines, so the text is read as written, with no
   terminal emulator.
2. It waits at most `cfg.SignInLinkTimeout` until the written text holds the prompt `Paste the authorization code`,
   then takes the link: the first match of `https://\S+` in the text before the prompt. A limit passing:
   `the Antigravity CLI showed no sign-in link within <n> seconds: the output of the installed Antigravity CLI is not
   what Duq expects`. An end of output first: `the Antigravity CLI showed no sign-in link`.
3. `d.Link(ctx, "Open this link to sign in with Google", link)`, `d.Ask(ctx, "Paste the authorization code from the
   page.")`, then the code and a carriage return are typed.
4. It waits at most `cfg.SignInOutcomeTimeout` for the end of the CLI's output and its exit. Exit 0, then
   `SignedIn` true: signed in. Any other exit: `the Antigravity CLI refused the code: <text>`, `<text>` what follows
   `Error: ` on the last line that starts so. Exit 0 with `SignedIn` false: `the Antigravity CLI reported a sign-in
   that its status does not show`. A limit passing: `the Antigravity CLI showed no outcome of the code within <n>
   seconds: the output of the installed Antigravity CLI is not what Duq expects`.
5. The CLI is stopped and its pseudo-terminal closed on every path.

The Antigravity adapter's import rule gains `github.com/creack/pty`.

Contract test `TestTheInstalledCLIShowsItsSignInLink` in `internal/engine/antigravity`, in the pipeline like the
Claude one: it installs the CLI with `Adapter().Setup.Install` into a temporary home, calls `begin` with the link limit
of `deploy/.env.example`, checks that the link is `https://accounts.google.com/o/oauth2/auth?…` whose `redirect_uri`
is on `antigravity.google`, and stops the CLI. It types no code: the outcome would need Google's token endpoint. The
refusal is held by a unit test on the output recorded from 1.5.32 (`testdata/refused.txt`).

### D-5. Which messages are answers: the table `sign_in_questions`

```sql
-- +goose Up
CREATE TABLE sign_in_questions (
    id          bigserial PRIMARY KEY,
    asked_at    timestamptz NOT NULL DEFAULT now(),
    answered_at timestamptz
);
```

Adapter `internal/questions/postgres` (`engine.Questions`): `Open` inserts and returns the row; `Answer` sets
`answered_at = now()`; `CloseOpen` sets `answered_at = now()` where it is null; `Covers(t)` is
`EXISTS (… WHERE asked_at <= $1 AND (answered_at IS NULL OR $1 <= answered_at))`, `t` truncated to the second by the
platform, so `asked_at` is compared truncated to the second too (`date_trunc('second', asked_at) <= $1`).

The routing of a message of the owner in the default channel (`agent.accept`), in order:

1. A question of this process waits for its answer: the message is the answer. It is deleted (`Delete`), the question
   is answered (`Answer`), the text goes to the waiting `Ask`. Nothing goes into the inbox.
2. Otherwise, `Covers(m.Sent)`: the message answered a question of a sign-in that is gone (the core restarted). It is
   deleted and the owner is sent `That answer came to a sign-in that is no longer running; it was not used.`
3. Otherwise the message goes into the inbox as today.

A message of anybody else gets the private reply, as today. Any error (delete, store, send) is returned, so the
message is not confirmed and the core stops (fail fast); the channel delivers it again after the restart, and rule 2
deletes it then. `Start` calls `CloseOpen` before anything is received, so a question of a dead process covers only
what was sent before the restart.

### D-6. The sign-in in the core

`agent.New` takes `Setup`, a value the composition root builds:

```go
type Setup struct {
	Channel   channel.Setup     // the default channel
	SignedIn  func(context.Context) (bool, error)
	Login     func(context.Context, engine.Dialogue) error
	Questions engine.Questions
	Progress  engine.Progress
}
```

- **Start.** After failing interrupted turns, `Start` calls `CloseOpen`, finds the owner's account in the default
  channel (none: `the owner has no account in the default channel <name>`), and asks `SignedIn`. Signed in: it greets
  as today. Signed out: it signals the sign-in. A `SignedIn` error stops the start.
- **The sign-in loop**, a part of `Run`, waits for a signal on `signIn` (a channel of capacity one). On each signal it
  asks `SignedIn`; signed in, it waits again. Otherwise it runs attempts:
  1. `Login(ctx, dialogue)`.
  2. Success: it sends the owner `Signed in.`, reports `{Signed in., OutcomeSignedIn}`, greets as `Start` does, and
     waits for the next signal.
  3. A failure of the attempt: it reports `{The sign-in failed: <error>, OutcomeNone}` and asks, through the same
     `Ask`, `The sign-in failed: <error>. Send me any message to try again.`; the answer (deleted like any) starts the
     next attempt.
  4. An error of the dialogue itself (a send, a delete, the store, the progress) is wrapped in `errDialogue`; it is
     reported `{<error>, OutcomeFailed}` and returned: `Run` ends and the core stops with it.
- **The dialogue** (`agent.dialogue`, implementing `engine.Dialogue`):
  - `Link`: sends `<prompt>:\n<link>` to the owner's address, reports `Sent you the sign-in link in <channel>.`
  - `Ask`: `Open`s a question, makes it the waiting one, sends the question, reports `Waiting for your answer in
    <channel>.`, and waits for the answer from `accept` or for the end of ctx; an answer of only spaces is asked again
    (a new question); otherwise it reports `Answer received.` and returns the text.
- **A turn on a signed-out engine.** When a step fails with `engine.ErrSignedOut`, the runner signals the sign-in
  (without waiting) and the turn finishes with its error as any failed turn: the owner reads `Turn failed: the engine
  is signed out.` and then the link.
- **The greeting** of the first start is sent only once the engine is signed in.

The waiting question is the only state shared between the loop and `accept`; it lives under a mutex and holds the
question's identifier and a channel of capacity one for the answer.

### D-7. Progress on the bus and the installer

`proto/duq/signin/v1/progress.proto`:

```proto
message Progress {
  string text = 1;
  Outcome outcome = 2;
}
enum Outcome {
  OUTCOME_UNSPECIFIED = 0; // the sign-in goes on
  OUTCOME_SIGNED_IN = 1;
  OUTCOME_FAILED = 2;      // the core stops
}
```

`internal/bus`: `SignInProgressSubject = "duq.signin.progress"`; `Publish(nc, subject, requestID, out)` (core NATS,
no stream: a progress nobody follows is of no use later); `Subscribe(url, program, subject)` returning a
`Subscription` with `Next(ctx, out)` and `Close`, so that the installer needs no NATS type. The request identifier of a
progress is `signin`. `cmd/duq` implements `engine.Progress` with `bus.Publish`.

`duq install`, after the pairing:

1. `Subscribe` to `nats://127.0.0.1:<DUQ_NATS_PORT>` (the bus is up: the pairing's step started it), before anything
   can publish.
2. `duq login --status` in a one-off container (as today; 2 ends the installer).
3. `Starting Duq`: `docker compose up -d --wait`.
4. `Node`, as today.
5. Signed out at step 2: `Follow(ctx, "Signing in the engine in <channel>", next)`, where `next` returns each
   progress's text, done at `OUTCOME_SIGNED_IN`, and an error with the text at `OUTCOME_FAILED`.
6. `Done`, as today.

Ctrl-C at step 5 ends the installer with `duq: interrupted` and the status 130; the core goes on with the dialogue.
The installer neither polls nor reads the core's health for this: it follows the events.

`internal/install/screen`: `Screen` gains `Follow(ctx, title, next func(ctx) (line string, done bool, err error))`:
styled, the duck paddles beside the title and each line is printed above it, then the title with its mark; plain, each
line is printed. Removed: `SignIn`, `Code`, `StyledSignIn`, `PlainSignIn`, `ForSignIn`, `codeCheck`, `LinkHint` and the
installer's `linkHint`, `signIn` and their tests. The pairing's `Link`, hint and QR code stay.

### D-8. `duq login`

`duq login --status` stays as it is. `duq login` without it exits with the status 1 and
`duq: the engine is signed in through the default channel; duq login takes --status only`. The two sign-in limits
move to the core's configuration (`config`), with the same rules; `duq login --status` does not read them.

### D-9. Choices made where the owner's decisions leave a detail open

1. The dialogue's two steps are `Link` and `Ask`; the outcome is reported by the core, the same text for every engine.
2. A failed attempt is not retried by itself: the owner's next message starts the next one (no loop without the owner).
3. Every answer of the dialogue is deleted, the "try again" answer too: one behaviour.
4. An answer that arrives for a sign-in of a stopped process is deleted and not used, and the owner is told.
5. A turn on a signed-out engine is a turn: it is in the journal with its failure, and it starts the sign-in.
6. The greeting of the first start comes after the sign-in, so that "Write to me here" is true when it is read.
7. The pseudo-terminals of the two screen-reading sign-ins have a fixed size, a constant of each workaround file.
8. A progress is published on core NATS, not a stream, and the installer subscribes before it starts the core.

## Testing

- `Pipeline:` tests:
  - `internal/questions/postgres` on its own Postgres: `Covers` before, during and after a question; `CloseOpen`.
  - `internal/engine/antigravity`: the link and the prompt read from the recorded output; the limits with the fake
    `after`; the refusal text from the recorded refusal; the contract test against the installed CLI.
  - `internal/engine/claude`: the existing tests, with `begin` on the fixed size.
  - `test/e2e`: the core refuses an unknown `DUQ_DEFAULT_CHANNEL`; `duq login` without `--status` refuses.
  - `internal/install/screen`: `Follow` styled and plain.
- On the production installation (A-13), with the real Telegram and runtimes: every other scenario of the spec delta,
  for each of the three engines.

## Risks / Trade-offs

- The core and a one-off `duq pair` must not poll the bot together; the order keeps them apart at installation. A
  re-run that pairs again while the core runs has this problem today already.
- `Covers` compares the platform's clock with the database's. An answer is typed seconds after its question, so a few
  seconds of difference do not matter.
- A message the owner sends while a question waits is taken as the answer, whatever it says.
- A core that stops for a failed send is restarted by Docker, which starts a new sign-in: the owner sees a new link
  each time the send works again.
- The Antigravity sign-in now depends on the CLI's screen, as the Claude one does; the contract test detects a change
  of the link and the prompt.

## Migration

`0005_sign_in_questions.sql`. The production `.env` gets `DUQ_DEFAULT_CHANNEL=telegram` from the installer's next run.
The open change `version-greeting` must drop `users.default_channel`, read `DUQ_DEFAULT_CHANNEL`, renumber its
migration and greet only after the sign-in.
