## Context

Four findings of the audit of 22.12.2026 (F164, F191, F192, F74) have one origin: a port leaves out what its caller
relies on, or its double cannot hold a state the port's types allow, and the tests stand where the rule is the same
on both sides. The fix of each is at the port: its sentence, and a case of its suite or a state of its double.

## Structure

No package, port, method of a port, table, variable or library is added.

| Name | What changes | Decision |
|---|---|---|
| `engine.Request.Tools` | Its comment says the calls of a step come one after the other, never two at once | D-1 |
| `enginetest.Contract` | Runs every case in a bubble of `testing/synctest`; gains the case of two calls in one model call | D-2 |
| `enginetest.notes` | The suite's provider fails a call that runs beside another, and returns a call once the bubble waits | D-2 |
| `identity.Identity.Resolve` | Its comment says the user may be a person who is not the owner | D-3 |
| `identitytest.Identity.Know` | New: makes an account that of a new person who is not the owner; called by tests alone | D-3 |

`internal/engine/enginetest` imports `testing/synctest` and `sync/atomic` of the standard library;
`internal/identity/identitytest` imports `strconv`.

## Decisions

**D-1. The promise is the port's, not a lock of its caller.** The agent appends the approvals of a step to a slice
and names them by order. A lock around the slice would keep the slice whole and still leave the names to the order
two calls happen to arrive in. The native adapter runs the calls of a model call in a loop; the remote client reads
its stream in one loop and runs a call before it reads the next event. Both already do what the sentence says.

**D-2. The case does not wait for luck.** A provider that only counts the calls inside it sees an overlap when two
goroutines are inside at the same instant: an engine that starts eight calls at once passed such a case ten runs out
of ten. So a call of the suite's provider waits by `synctest.Wait` until every other goroutine of the bubble waits,
and returns then. An engine that makes a second call beside the first has made it by that moment, and the second
call finds the first inside and fails with `two calls of the provider ran at once`. An engine that makes its calls
one after the other waits for the first result, which is what `synctest.Wait` waits for. The wait is for a
condition, with no time in it. Every case runs in the bubble, so that one function runs them all; the five
implementations of the port pass the suite in it as they are.

**D-3. The double holds what the type allows; the port gains no method.** `Know` is a method of the double, not of
the port: nothing in Duq creates a person who is not the owner, and a method of the port for tests alone would be a
method nobody calls. The person's identifier is `user-<n>`, the place of its account among those made known. The
contract of the port runs on the identity in memory twice, empty and beside such a person, so that what the port
promises of the owner is seen to hold when the owner is not the only user.

## Risks

- The suite's case shows what an implementation does with the calls its own runtime makes. The fakes of a vendor's
  CLI in the tests of the Claude and the Antigravity adapter make their calls one after the other, so the case says
  nothing of a CLI that makes two at once: inside `duq engine` those calls reach the remote server's provider at
  once and are put in a row by the remote client, which `engine-isolation` tests.
