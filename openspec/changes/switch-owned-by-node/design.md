## Context

**The command.** `enginecommand.Command` is given the engine the core was started with (`DUQ_ENGINE` of the core's
environment, a copy of `.env` made when the stack started) and a function that asks the node. `switchEngine`
compared the name asked for with that copy first and answered `Engine: <name>` without the node when they were
equal.

**The node.** `cmd/duq-node` built `node.NewService` and gave it to `node.Run`, which set the service's stop. The
handler `SwitchEngine` passed its own context to the switch, `host.Installation.Switch`, which starts `duq switch`
by `exec.CommandContext`. grpctunnel v0.4.0 derives the context of a handler from the tunnel's stream
(`tunnel_server.go`, `serve`: `ctx, cancel := context.WithCancel(...)`, `defer cancel()`), so the end of the tunnel
ends every handler's context. `duq switch` recreates the core, whose end is the end of the tunnel.

**The switch.** `install.Switch` rewrites `.env` only when it names another engine, then runs
`docker compose up -d --wait`. With `.env` and the running stack in agreement it changes nothing and prints the
engine.

**After a switch.** The core that starts finds the command without an end and asks the engine command to resume it
(`commands-apart`): the owner is answered `Engine: <name>` with the buttons of the others.

## Structure

No package, port, table, variable, message or library is added.

| Name | What changes | Decision |
|---|---|---|
| `enginecommand.Command.switchEngine` | Asks the node for every name; the branch on the core's copy before the node is gone | D-1, D-2 |
| `node.Node` | New: what a node is built from, the name, the revision, the log and the two functions of the machine | D-3 |
| `node.Run` | Takes `node.Node`; builds the service with its context and its stop | D-3 |
| `node.NewService`, exported `node.Service` | Removed | D-3 |
| the service's `SwitchEngine` | Runs the switch in the context of `Run`; logs how it ended | D-3, D-4 |
| `cmd/duq-node` | Gives `node.Node` to `node.Run` | D-3 |

`internal/command/enginecommand` and `internal/node` import nothing new. `host.Installation.Switch` keeps its
signature: the context it is given is now the node's.

## Decisions

- **D-1 The node is asked for every name.** `switchEngine` sends `Switching the engine to <name>.` and calls the
  switch, whatever the name. `duq switch` already does the right thing for each case: it rewrites `.env` when it
  names another engine and starts the stack. So `/engine <the engine the core runs on>` returns an installation
  whose `.env` was left on another engine by a start that failed.

  *Rejected:* `duq switch` writes `.env` back when the start fails (the audit's repair): a write after a write, and
  the stack may be half started on the new engine. *Rejected:* the core reads `.env` or asks the node which engine
  the installation is on: a second reader of one fact and a new call, where asking for the switch is enough.

- **D-2 What the owner is told when the node switched and the core still runs.** The node answers without an error
  only after the stack was started on the engine. A core that still runs then is on that engine or is not of that
  stack. On the engine asked for, the command answers as `/engine` without a name is answered, the same reply the
  core that starts gives a resumed switch: the owner sees one answer whether Docker Compose recreated the core or
  not. On another engine the answer stays `Engine not switched: the stack was not started again.` The comparison
  with the engine the core runs on is made after the node answered, and tells what this process is, which no file
  holds.

  The check of the core's context after the switch stays: a core that is stopping sends nothing more, and the core
  that starts resumes the call (`commands-apart`).

- **D-3 The service is built by `Run`, with the node's lifetime.** `Run` makes its context with its stop and builds
  the service with both: the switch of the service is the node's function bound to that context. There is one
  constructor of a service, inside `Run`, so no service exists without its stop, and no caller holds a service that
  is not run. The request's context reaches nothing the switch starts.

  *Rejected:* `context.WithoutCancel` of the request's context in the handler (the audit's repair): it cuts the
  node's stop off as well and needs a second cancellation to put it back. *Rejected:* a stop that does nothing in
  `NewService`: the service is still built in two steps.

- **D-4 The handler waits and answers; the node logs the end.** The handler calls the switch and returns its error
  as before: while the tunnel lives, the core is answered. When the tunnel ended first, the answer goes nowhere and
  the switch goes on. The node logs one line when the switch returns: `engine switched` at the level of
  information, or `engine not switched` at the level of an error with `error`, both with `request_id` and `engine`.
  The line `engine switch request` stays.

  *Rejected:* the switch in a goroutine of its own with an answer at once: the refusal of an unknown engine would
  no longer reach the chat.

## Risks

- `/engine <the engine Duq runs on>` with no node connected is refused where it was answered. The menu, `/engine`
  without a name, still needs no node.
- `/engine <the engine Duq runs on>` runs `docker compose up -d --wait`. When the image of `.env` was pulled anew or
  a service is down, the stack is brought to what `.env` names, and the core may be recreated: the core that starts
  then answers the call.
- A switch whose start failed after the core was stopped is told by the node's log alone.
