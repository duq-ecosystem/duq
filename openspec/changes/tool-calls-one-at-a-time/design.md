## Context

`engine.Request.Tools` is promised the tool calls of a step one at a time. The native adapter keeps the promise by a
loop. An adapter of a vendor's runtime does not make the calls itself: the runtime's CLI makes them as MCP requests,
each served by a goroutine of the HTTP server, and the bridge handed each to the provider at once.

## Structure

No package, port, table, variable, timer or library is added.

| Name | What changes | Decision |
|---|---|---|
| `mcpbridge.step` | Gains `turn`, a channel of one place that the call that runs holds | D-1 |
| `mcpbridge.Bridge.call` | Takes the turn of its step before it calls the provider and gives it back when it returns | D-1 |
| `remote.runStream` | `pending`, the map of calls by identifier, and `nextID` go; `calls` numbers the calls and `waiting` takes the result of the one in flight | D-2 |

## Decisions

**D-1. The row is made where the calls enter, by the step's own turn.** The turn belongs to the step and not to the
bridge, and it is not the bridge's mutex. A call takes the mutex only to read the step and, after the provider has
returned, to record its parts; while the provider runs it holds the turn alone. `Offer`, `Taken` and `Close` take
the mutex alone and never a turn. So nothing waits in a circle: the offer of the next step and the end of a step
never wait for a tool, and a call that outlives its step (`Pipeline: A late error of a tool does not fail the next
step`) holds the turn of the step that ended, which no call of the next step asks for. The bridge's mutex could not
be the turn: held while a tool runs, it would make `Taken` wait for that tool, and the step outlive its timeout.

The turn is a channel and not a `sync.Mutex`, as `remote.Server.running` is: a goroutine that waits for a channel is
one `testing/synctest` sees waiting, so the test waits for the second call to arrive by `synctest.Wait`, with no
time in it.

**D-2. The identifier of a tool call stays; the table goes.** With one call in flight the server needs one place for
its result. It still needs the identifier: a call the served step gave up (its context ended) may be answered later,
when the next call waits, and only the identifier tells that result from the next call's. A result whose identifier
is not that of the call in flight ends the stream with `InvalidArgument`, as before.
