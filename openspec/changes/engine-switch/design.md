# Design

## Context

See `proposal.md`. `install.Run` already switches an installation: with `DUQ_ENGINE` in the environment naming another
engine, `configure` writes that engine, `kept` drops the kept `DUQ_ENGINE_URL` and `DUQ_ENGINE_RUNTIME`, `profiles` and
`url` take theirs from the adapter, and `runtime` takes a path the environment names when it is an executable file,
and runs the vendor's installer otherwise. `starting` returns the commands that start the stack for an engine: for an
engine without a runtime the removal of the service `engine` first, then `docker compose up -d --wait`. `duq deploy`
finds the install directory as the directory of the running program.

## Goals / Non-Goals

**Goals:** one command, no question, the time of one `docker compose up -d --wait`; the values of `.env` computed by
the code the installer computes them with.

**Non-Goals:** a switch from the chat; any change of the installer, of the stack or of the engines.

## Decisions

### D-1. The command `duq switch <engine>`

`cmd/duq/switch.go` adds the command beside `deploy`: `run` hands `args[1:]` to `p.switchEngine` when `args[0]` is
`switch`. It takes exactly one argument; any other count ends it with the exit status 2 and
`usage: duq switch <engine>`. The install directory is the directory of the running program, found as `deploy` finds
it (`p.open.executable`, `filepath.EvalSymlinks`). `$HOME` that is not defined ends it with `$HOME is not defined`, as
in `install`. It calls `install.Switch` inside `untilInterrupted`.

Rejected: a flag `--dir` — the program of an installation lies in its install directory, and `deploy` already relies
on it.
Rejected: a subcommand of `duq engine` — that word is the service of a vendor's runtime.

### D-2. `install.Switch`

`internal/install/switch.go`:

```go
// SwitchOptions is what a switch of the engine runs with.
type SwitchOptions struct {
	Dir    string // the absolute path of the install directory
	Engine string // the engine to switch to
	Home   string // the home directory of the user
	Out    io.Writer
	Err    io.Writer
}

func Switch(ctx context.Context, o SwitchOptions) error
```

In this order, the first step that fails ends it:

1. `registry.Get(o.Engine)`; an unknown name fails with `unknown engine "<name>": one of <names>`, the names of
   `registry.Names()` joined by `, `.
2. `installed(o.Dir)` reads `.env`, as `Deploy` does; a directory without one fails with its error.
3. When `.env` already names the engine, it writes `Engine: <name>` and a newline to `o.Out` and returns nil: nothing
   is written and nothing is started.
4. For an adapter with a runtime the path is `filepath.Join(o.Home, adapter.Setup.Executable)`; when `executable` says
   it is not an executable file, it fails with
   `the runtime of <name> is not installed at <path>: run the install command with DUQ_ENGINE=<name>`.
5. `configure` with an `Options` whose `Dir` is `o.Dir` and whose `Env` answers `DUQ_ENGINE` with the engine and, for
   an adapter with a runtime, `DUQ_ENGINE_RUNTIME` with the path of step 4, and nothing else. `resolve` takes
   `DUQ_ENGINE` from that environment, `kept` drops the kept address and runtime, `runtime` returns the named
   executable without running an installer, and every other variable keeps its value. No `Screen` is needed: no
   finder that asks is reached, because `.env` holds every variable an installation writes.
6. `replace` writes `.env`.
7. The commands of `starting(options, o.Engine)` run in order by `commands`, with their output on `o.Out` and `o.Err`.
8. It writes `Engine: <name>` and a newline to `o.Out`.

Steps 1 to 5 are one function `switched(dir, engine, home string) (text string, changed bool, err error)`, which runs
no program and is what the unit tests call.

Rejected: asking the engine for its sign-in status first (`login --status` in a container) — it costs more than the
switch, and a signed-out engine already says so to the owner.
Rejected: restoring `.env` when the stack does not start — the command fails loudly, and the same command is the way
back.
Rejected: running `install.Run` with a reduced set of steps — the installer would need a mode, and its steps of the
channel, the owner and the node have nothing to do with the engine.

## Risks / Trade-offs

- The engine switched to is signed out → its first answer is the sentence of `engine.ErrSignedOut`, which names the
  install command. Accepted.
- A runtime the vendor's installer put elsewhere than `$HOME/<Setup.Executable>` is reported as not installed → the
  install command with `DUQ_ENGINE` writes its path. Accepted: the installer puts it there.

## Migration Plan

None. The command appears with the program a deployment puts into the install directory.
