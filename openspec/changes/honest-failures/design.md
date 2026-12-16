# Design

## Decisions

### D-1. An undelivered answer is redelivered by the existing start

The runner keeps every turn without `answer.delivered` open, in journal order; `advance` delivers a finished open turn
before it runs the next one, and `Run` calls `advance` first. So after a restart the answer is sent from the journal
with no new mechanism. `deliver` now returns the send error; `Run` returns it, the core exits with `duq: <error>`, and
Docker Compose restarts the container (`restart: unless-stopped`). A send cut short by the end of the core's context
is not an error: the turn stays open the same way.

### D-2. The greeting fails the start

`greet` returns the send error; `Start` returns it; the core exits before it listens. `owner.greeted` is appended only
after `Send` returned nil, as before.

### D-3. Telegram at start

`CheckToken` returns every error of `getMe`: a 401 or 404 as `DUQ_TELEGRAM_BOT_TOKEN: <error>`, any other as
`telegram getMe: <error>`. The polling loop and its backoff are unchanged.

### D-4. The fixed reply

`take` returns the send error of the fixed reply; `Receive` returns it before it advances the offset, so the update
is not confirmed.

### D-5. One error for a reply without usage

`engine.ErrNoUsage` (`the engine reported no usage.`) replaces the Antigravity adapter's own error. The Claude adapter
reads `usage` of the result line and the native adapter `usage` of the response as pointers; an absent object is
`ErrNoUsage`, checked after the finish reason and the text.

### D-6. The Claude token is checked by one step

`Login` makes one step with the pasted token through the adapter's own path (`timed` → `step` → `process` → `call`):
the system text `Answer in one word.` and the user message `Hello`, within `DUQ_ENGINE_TIMEOUT`, in a new session of a
new process, which is then closed. The step takes the token as an argument; `Step` loads the kept token and passes it.
The CLI's `authentication_failed` is the internal `errTokenRefused`: `Step` turns it into the signed-out error and
removes the kept token, as before; `Login` prints `Claude refused this token.` and asks again. Any other error of the
check ends `Login` and keeps nothing.

### D-7. Exit status of `duq login --status`

`LoginStatus` wraps any error in a `codedError` with the status 2; `main` exits with the status of a `codedError`,
with 1 for any other error, and prints `duq: <error>` for every error but the silent "not signed in". The installer
already ran the sign-in only on the status 1 and failed on any other; its output reaches the installer's terminal.

### D-8. The pipeline builds the image before the tests

The step `Build the image of the commit` runs `docker build --build-arg REVISION=$GITHUB_SHA` with the tag
`<repository>:$GITHUB_SHA` of `.env.example`. The stack test looks that image up by the commit of the checkout with
`docker image inspect` and fails when it is absent; it builds nothing. The push steps push that tag.

### D-9. Tests

Narrow tests of one unit, with no imitation of an outside system: the Telegram channel and the agent's channel point
at a port nothing listens on, so every send fails for real; the agent's journal is Postgres in a container the test
starts from the image of `compose.yaml` (testcontainers' log and port wait strategies are the only timers, the
library's); the usage checks decode a line without `usage`; the login status runs the built program. Delivery after a
restart, the greeting after a restart and the Claude token check need the real Telegram and the real CLI and are
verified on production.
