## Context

A runtime is started with `Setpgid`, so its identifier is also the number of its group, and every process it starts
is born into that group. The kernel keeps an exited process, with its identifier and its group, until its parent
collects the exit; after that the number is free.

## Structure

No package, port, table or variable is added. `internal/engine/process` imports `golang.org/x/sys/unix`
(documentation read: `pkg.go.dev/golang.org/x/sys/unix#Waitid`, and `waitid(2)` for `WEXITED` and `WNOWAIT`).

| Name | What changes | Decision |
|---|---|---|
| the wait of `Start` | Waits for the exit uncollected, kills the group, then `cmd.Wait` | D-1 |
| `exited` | New: `unix.Waitid(P_PID, pid, WEXITED\|WNOWAIT)`, called again when a signal interrupts it | D-1 |
| `killLeader` | New: `os.Process.Kill`; `os.ErrProcessDone` is no error | D-2 |
| `Process.Kill` | Calls its kill; reads `exited` no more | D-2 |
| `killGroup` | Deleted | D-1 |

## Decisions

- **D-1 The group is killed while the exited leader is uncollected.** In that state the number is the runtime's by
  the kernel's own rule, and the group has at least the leader, so the kill finds it. The error of `Waitid` and of
  the kill are joined into the error of the wait, and `cmd.Wait` runs in every case.

  *Rejected:* killing the group after `cmd.Wait` and tolerating `ESRCH`, the form this change removes.

- **D-2 A kill kills the leader, and the leader's exit kills the group.** `os.Process.Kill` cannot signal a process
  whose exit was collected: the standard library orders the two itself. The group is then killed by the wait (D-1),
  in the same goroutine that collects the exit, so no order between two goroutines is left to guard.

  *Rejected:* a mutex and a flag in `Start` that order a kill of the group against the collection: a second owner
  of what `os.Process` owns.

## Verification

`test/integration` (programs are started only there): the scenarios of `A started runtime` and `A stopped runtime
logs nothing later` on the real `sh`, and a runtime killed at its exit 500 times, whose kill and wait never return
`no such process`. With `ESRCH` no longer tolerated and the old order, two of the existing tests fail with
`no such process`.
