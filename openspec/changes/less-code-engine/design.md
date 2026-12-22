## Structure

No package, port, table, variable or library is added or removed; no import rule changes. Finding by finding:

- **`process.Start`** (`internal/engine/process/process.go`). The goroutine that logs the runtime's standard error
  reads it with `bufio.Reader.ReadString('\n')`: a line of any length is returned whole, and the last line, one
  without a newline, is returned with `io.EOF`. Each line is logged without its newline as `engine stderr`; the end
  of the stream is no error, any other error is joined with the error of closing the pipe, as before. The type
  `lines`, a writer that kept the unfinished line itself, is gone. `bufio.Scanner` is not used: it bounds a line.
- **The agent file** (`internal/engine/antigravity/antigravity.go`). `agentFile` is a constant format with `%q` for
  the agent's name, `%t` for whether tools are offered and `%s` for the system text; `writeFiles` calls
  `fmt.Sprintf`. The name is the constant `duq`, whose `%q` is its JSON string; `text/template` escaped nothing, so
  the system text is written as before.
- **`Step` of the adapters of a runtime**. `antigravity.Engine.step` and `claude.Engine.step` each had one caller,
  the closure given to `process.Kept.Run`; their bodies are those closures. `claude.Engine.kill` had one caller, the
  function given to `context.AfterFunc` in `call`; it is that function.
- **`claude.Engine.result`** holds the cases of `outputLine.outcome`, its one caller's callee, in the same order,
  after its own three: a lost session, a refused token, the limit, `max_tokens`, `refusal`, a failed result, no
  usage.
- **`remote`**. `runToolCall` runs the tool and sends its result; `fromReply` builds the usage as `toReply` does.
- **`SignedIn`** of `native` and `antigravity`: the signed-out outcome is told first, then `return err == nil, err`.
- **`native.listTools`**: an empty list gives an empty slice; the field `tools` of the request is `omitempty`, which
  omits it as it omits nil, and the other reader is `slices.ContainsFunc`.
- **`enginetest.CredentialsContract(t, credentials)`** takes one keeper that keeps nothing and runs four steps in
  order, each followed by `Load`: nothing kept, a removal of nothing, a saved secret loaded, a removed secret not
  kept. **`enginetest.Contract`** compares the usage of a reply with the usage of the last model call of the script
  and the last watched text with the text of the expected message.

## Decisions

- **D-1** No behaviour changes, so no test of new behaviour is written. The tests that exist cover every changed
  part: the contract suite on the three engines and behind gRPC, the tests of the adapters, and for `process.Start`
  the tests of `test/integration/process_test.go` (a line of 70 000 bytes, the last line without a newline 500
  times, a child that holds standard error).
- **D-2** The one test made stricter is the test of the agent file, which compared fragments: it compares the whole
  file, and was seen to pass on the code before the change and after it.
