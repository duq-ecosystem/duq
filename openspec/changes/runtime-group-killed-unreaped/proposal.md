## Why

`process.Start` runs a vendor's runtime as the leader of a process group and kills the group with
`kill(-pid, SIGKILL)`, in two places: `Process.Kill`, and the wait, which kills what is left of the group when the
runtime exits. The wait did it after `cmd.Wait` had collected the leader's exit
(`internal/engine/process/process.go`, `Start`). From that moment the kernel may give the leader's identifier to
another process, and a group of that number is no longer the runtime's. So:

- the kill of the wait went to a number that named nothing of the runtime's unless a child had outlived it, and the
  answer of the kernel to that, `no such process`, was swallowed in `killGroup` as "the group is gone already";
- `Process.Kill` guarded itself by reading `exited`, which is closed only after the wait has returned: between the
  collection of the exit and that close a kill went to the same stale number, and `killGroup` swallowed that too.

The swallowed error was the sign of the defect, not a case to tolerate: a signal was being sent to an identifier the
program no longer owned. The root is the order: the exit was collected before the group was killed.

## What Changes

Nothing the owner observes changes.

- The wait first waits for the leader's exit without collecting it (`waitid` with `WNOWAIT`), kills the group while
  the exited leader still holds its identifier and its group, and only then collects the exit with `cmd.Wait`. The
  kill of the group cannot find no process, so nothing is swallowed: any error of it is an error of the wait.
- `Process.Kill` kills the leader through its `os.Process`, which the standard library keeps from signalling a
  collected process (`os.ErrProcessDone`, which means the runtime is gone and is no error of a kill). The leader's
  exit kills the rest of the group, as above: the group is killed in one place.
- `killGroup` and the guard of `Process.Kill` on `exited` go, with the unit test of that guard.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-claude`: the requirement `The package internal/engine/process is what the adapters of a runtime share`
  names one more import, `golang.org/x/sys/unix`. Nothing a runtime or the owner observes changes: the requirements
  `A started runtime` and `A stopped runtime logs nothing later` hold as they are.

## Impact

Code: `internal/engine/process/process.go`, `internal/engine/process/process_test.go`,
`test/integration/process_test.go`, the import list of `internal/engine/process` in `.golangci.yaml`.

Stored: nothing.

Dependencies: `golang.org/x/sys/unix`, of the module `golang.org/x/sys` the repository already requires, for
`Waitid`: the standard library's `syscall` has no wait that leaves the exit to be collected.

Deliberately absent:

- No lock and no flag of "collected" beside the standard library's: `os.Process` already owns the fact that an
  identifier is no longer the runtime's.
- No tolerated `ESRCH`.
