Every task of sections 2 to 10 is one cycle of TDD: the scenario named is turned into one test, the test is seen to
fail for the reason expected, and only then the code is written. A task that only deletes names the test that held
the deleted code and is done when every test passes without it. Estimates of working lines are in `design.md`,
"Budget".

## 1. Facts of production, read before the code that rests on them

- [x] 1.1 Claude: the CLI's stream carries the usage of each model call. The CLI was not run by hand on production, as
      this task first asked; the fact is shown by 12.3 on `claude`: a turn with a tool is recorded with 69419 input
      tokens and the `hello` after it with 69546, so the first is its last call alone. The CLI's recorded streams
      (`internal/engine/claude/testdata`) hold the `message_start` with the three input counts and the `message_delta`
      with `output_tokens`.
- [x] 1.2 Antigravity: on production on `antigravity` ask Duq to list the connected servers, then send `hello`, and
      read `input_tokens` of the two `model.replied` events of the journal. Read on 22.12.2026: 88590, then 44565.
      The runtime adds up a prompt's model calls; what it reports of each is fact 3 of `design.md`, and task 7.8
      is its code.

The task 1.3 is removed, for it cannot be done: it read `native` before the change, and the change is deployed.

The code was written before the fact of 1.1 was observed. Four code tasks rest
on facts only production shows, and their tests show the adapter's logic against what a fake runtime is made to say,
not the vendor's runtime: 6.2 (the Claude CLI's stream carries the usage of each model call, fact 1.1), 7.5 (the
Antigravity runtime names a tool of Duq behind `mcp_duq_` and no other way), 7.6 (the Antigravity runtime takes
Duq's MCP server from the session request alone, the agent file naming none) and 7.8 (the Antigravity runtime sends
a usage update after each model call, fact 3 of `design.md`). Section 12 verifies them on production (12.3, 12.4,
12.8); a defect found there is fixed before the change is called done.

## 2. A runtime is a process group (`internal/engine/process`, `test/integration`)

- [x] 2.1 `Pipeline: Killing a runtime ends its output though a child held it`: an integration test in
      `test/integration/process_test.go`; then `Setpgid` in `process.Start` and the group's kill in `Kill`.
- [x] 2.2 `Pipeline: A runtime that exits by itself leaves no child`: an integration test; then the group's kill
      after `cmd.Wait` in the goroutine that waits.
- [x] 2.3 `Pipeline: Stop returns though a child holds standard error`: rewrite
      `TestStopReturnsThoughAChildHoldsStandardError` to require that the child is gone and both lines are logged;
      then `Stop` waits for standard error's end.
- [x] 2.4 Delete `drain`, the type `output` and its read deadline; `Pipeline: A runtime's last line of standard error
      is logged though it exited before Stop` and `Pipeline: An exit nobody asked for is logged and an asked one is
      not` pass unchanged.

## 3. `internal/engine/step` and `Kept`

- [x] 3.1 Move `Timed` to the new package `internal/engine/step` with its tests (`Pipeline: A step that outlasts its
      time limit is the timeout`, `Pipeline: A step that fails after its context ended returns the context's
      error`); add its depguard rule, take `process` out of the rule of `native`, add the row of `AGENTS.md` and of
      `docs/architecture.md` (`Pipeline: What every adapter shares of a step is imported by the adapters only`,
      `Pipeline: The shared code of the adapters is imported by the adapters only`).
- [x] 3.2 `Pipeline: The text so far is dropped at a tool call`: a test of `step.Written`; then `Written`.
- [x] 3.3 Replace `progress` of `claude`, the collecting fields of the ACP client and `written` of `native` by
      `step.Written`; the adapters' tests pass unchanged.
- [x] 3.4 `Pipeline: A kept runtime is started again when it does not serve the step`: `NewKept` takes the
      configuration; delete the fields the two adapters repeat.
- [x] 3.5 Delete `Kept.closed`, `engine.ErrClosed` and the tests of a step after `Close`.

## 4. The suite of the contract (`internal/engine/enginetest`)

- [x] 4.1 `Script`, `Scripted` and the case "an answer" of `Contract`, run on `Scripted` in
      `enginetest/engine_test.go`.
- [x] 4.2 The case of an offered tool call with its parts in order (`Pipeline: A reply has its parts in the port's
      order`).
- [x] 4.3 `Pipeline: Text written before a tool call is not in the reply`.
- [x] 4.4 `Pipeline: A step with two model calls reports the second call's usage`.
- [x] 4.5 `Pipeline: A call of a tool that was not offered does not fail the step`.
- [x] 4.6 `Pipeline: An answer without usage fails the step on every engine`.
- [x] 4.7 The case of an error of `Request.Tools.Call`, which fails the step.

## 5. The native adapter

- [x] 5.1 Run `enginetest.Contract` in `native_test.go` over an `http.RoundTripper` that plays a script; see the
      cases of usage and of a tool that was not offered fail.
- [x] 5.2 The usage of the last completion: delete `total` and `addUsage`.
- [x] 5.3 `Pipeline: The native engine tells the model the tool is unknown`: answer the model with
      `tools.UnknownTool`, record no part; delete the use of `engine.ErrToolRejected`.
- [x] 5.4 `Pipeline: A native answer of stop without text is a reply`: delete the adapter's own `engine.ErrNoText`.
- [x] 5.5 `Pipeline: A native stream without a finish reason ended early`.
- [x] 5.6 One struct of the stream's chunk in place of `completionResponse`, `choice` and the merged struct; delete
      the branch that copies `Type`.
- [x] 5.7 Delete the native tests the suite now holds.

## 6. The Claude adapter

- [x] 6.1 Run `enginetest.Contract` in the adapter's tests over a process of `processtest` that plays a script; see
      the cases of usage and of a tool that was not offered fail.
- [x] 6.2 `Pipeline: The Claude engine reports its last model call and not the result's sum` and `Pipeline: the
      Claude CLI's cache reads become the cache count`: read the usage off `message_start` and `message_delta`.
- [x] 6.3 Delete the kill on a foreign `tool_use` and its error.
- [x] 6.4 Delete `environment_test.go` and the Claude tests the suite now holds.

## 7. The Antigravity adapter

- [x] 7.1 Run `enginetest.Contract` in the adapter's tests over the ACP agent of the tests; see the cases of text
      around a tool call and of a tool that was not offered fail.
- [x] 7.2 `Pipeline: The Antigravity engine does not join the text around a tool call`: drop the text in
      `RequestPermission`.
- [x] 7.3 Delete the `rejected` flag and its error.
- [x] 7.4 `Pipeline: A prompt without usage fails with the runtime's last words`, `Pipeline: A prompt without usage
      and without words is the bare error`, `Pipeline: The Antigravity runtime's failed request fails the call with
      its text`.
- [x] 7.5 `Pipeline: A built-in tool of the runtime is rejected` and `Pipeline: A tool of Duq named behind the
      server's prefix is allowed when offered`: one prefix in `unprefixed`.
- [x] 7.6 `Pipeline: A session request names Duq's MCP server only when tools are offered`: the agent file names no
      MCP server.
- [x] 7.7 Delete `environment_test.go` and the Antigravity tests the suite now holds.
- [x] 7.8 `Pipeline: The Antigravity engine reports its last model call and not the prompt's sum`: the ACP agent of
      the tests plays a script as the runtime does, a usage update after each model call and the sum in the
      prompt's answer; see the suite's cases of several model calls fail on the sum; report the answer's usage less
      the usage update before the last.

## 8. The history and the bridge

- [x] 8.1 `Pipeline: A message of the history cannot close its element`: `html.EscapeString` in `transcript.Prompt`.
- [x] 8.2 `Pipeline: Two tool calls never share an identifier`: `rand.Text()` in the bridge; the test of
      `bridge_test.go` that accepted any identifier asserts the real ones.
- [x] 8.3 Delete `objectSchema`.
- [x] 8.4 `processtest.Bridge.Connect`: the one MCP client of the tests; delete the two others (`Pipeline: The tools
      of a step reach the runtime of a test through Step`).

## 9. The engine service

- [x] 9.1 `proto/duq/engine/v2/engine.proto`; delete the v1 file and name it under `FILE_NO_DELETE` of
      `proto/buf.yaml`; `buf generate` (`Pipeline: The retired package of the engine service passes the message
      contract`).
- [x] 9.2 `Pipeline: A failure of the served engine keeps its text`: delete the table of kinds and `failureError`.
- [x] 9.3 `Pipeline: A provider that lists no tool offers none to the served engine`.
- [x] 9.4 `Pipeline: The handler of a step returns after its reader`.
- [x] 9.5 `Pipeline: Closing the remote client closes its connection`: delete `remoteEngine` of `cmd/duq/engine.go`.
- [x] 9.6 `Pipeline: A tool result above gRPC's bound fails the step by name`: a test only; no code.
- [x] 9.7 `Pipeline: A step through the service keeps the engine's contract`: run `enginetest.Contract` over
      `bufconn`; `Pipeline: A cancelled step is cancelled in the served engine`, `Pipeline: A tool result nobody
      waits for ends the step`, `Pipeline: A tool call with no tool offered ends the call` and `Pipeline: Remote
      engine forwards tool listings and tool calls over gRPC` pass.

## 10. The port and the composition root

- [x] 10.1 Delete `engine.ErrToolRejected`; no file names it.
- [x] 10.2 `adapter.Adapter.New` returns the engine alone; delete the error's handling in its callers.
- [x] 10.3 `credentials(adapter, name, dir, store)` in place of `signInPlace`; delete `dirCredentials` and
      `dirError`; `Pipeline: A kept sign-in that cannot be read names the engine's directory` of `structure-core`
      passes unchanged.

## 11. Checks

- [x] 11.1 `go build ./...`, the linter, `buf lint`, `buf breaking` against `master`, `govulncheck`, `gitleaks`.
- [x] 11.2 `go test -short -race -count=1 ./...` and `go test -race -count=1 -v ./...`
      (`Pipeline: Every implementation of the engine port passes the one suite`, the linter's scenarios of the
      three capabilities, `Pipeline: Claude CLI arguments allow only Duq's loopback MCP server when tools are
      present`, `Pipeline: Another description of a tool starts another runtime`, the scenarios of `prompt-cache`
      and of `architecture` that the delta repeats unchanged).
- [x] 11.3 `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`.
- [x] 11.4 Count the working lines added and removed against `design.md`, "Budget"; a growth the budget does not
      name is reported, not kept.

## 12. Deployment and verification on production

- [x] 12.1 Merge by a pull request with its checks green; the pipeline deploys `master`.
- [x] 12.2 `Core answers through the native engine`, `Core answers through the Claude engine`, `Claude engine
      keeps its process between steps`, `The owner talks to Duq on the engine of a vendor's CLI as before`.
- [x] 12.2.1 `Core answers through the Antigravity engine`, its messages answered by one process `agy`.
- [x] 12.2.2 Of 12.2: `Native engine names the model of the configuration`: `deepseek-flash` alone in the requests the
  core held in its memory on production on 23.12; the scenarios of `Every engine adapter keeps one contract` and `The
  model gets the context from the journal` that are not `Pipeline:`, by the turns of 23.12 on the three engines, a
  refused call of a built-in tool as 12.6 says; `Engine takes user messages in a row`, a message after a failed turn
- [x] 12.2.3 The five failures of an answer nobody can cause on production (the time limit, an answer cut off,
  refused, without text, without usage) are `Pipeline:` scenarios: the tests of the adapters show each
- [x] 12.3 `An answer after a tool holds only the answer` on each engine; `The context's size after a turn
      with a tool is the size of its last call` on `claude` and on `native`.
- [x] 12.3.1 `The context's size after a turn with a tool is the size of its last call` on `antigravity`: 23380
      input tokens for the turn that listed the servers, below the 23543 of the `hello` after it.
      Antigravity, read on 22.12.2026 on 267ca8f8, Antigravity CLI 1.5.32: the recorded exchange of a turn with a
      tool (`internal/engine/antigravity/testdata/tool.jsonl`) holds a usage update of 2449, 66, 46942 after the
      first model call and of 4665, 191, 94284 after the second and in the answer; the journal's `model.replied` of
      that turn holds `input_tokens` 49558 and `cache_read_input_tokens` 47342, the second call alone (88590 in
      1.2), and its text part is the answer alone.
- [x] 12.4 Antigravity: `Owner lists the connectors on the Antigravity engine`. A record `tool rejected` names the
      form the runtime really uses: correct the delta and 7.5 to it, have it approved, deploy again. No answer with
      the agent file without the server: revert 7.6 and report.
      Read on 22.12.2026 on 267ca8f8, Antigravity CLI 1.5.32: the owner was answered with the list, and the
      recorded exchange of that turn (`internal/engine/antigravity/testdata/tool.jsonl`) holds the runtime's
      permission request for `mcp_duq_connectors_list`, the adapter's answer `allow`, and the call of
      `connectors_list` at the bridge, the server named by the session request alone; the log of the service
      `engine` held no `tool rejected`. 7.5 and 7.6 stand.
- [x] 12.5 `The running Claude CLI holds its own variables only`.
- [x] 12.5.1 `The running Antigravity runtime holds three variables`: `/proc/<pid>/environ` of the running runtime in
      the service `engine` held exactly the three.
- [x] 12.6 `Tool permission is rejected` and `Engine rejects a permission request`: ask Duq on `claude` and on
      `antigravity` to run a shell command; the owner is answered, no command runs: answered on production on 23.12,
      on both; neither runtime has a shell to ask permission for.
- [x] 12.7 `An unexpected exit of the Claude CLI is logged`.
- [x] 12.7.1 Of 12.7: `A signed-out Antigravity runtime is told to the owner`: seen on production on 23.12; `The
  sign-in shows no log record`: nothing between the CLI's dialogue and `Duq is installed.` when the owner signed in to
  `claude` on 23.12
- [x] 12.8 `The second turn on the Claude engine reports its cache reads` and `A turn on the Antigravity engine
      records the runtime's cache reads`.
- [x] 12.9 After a turn on `claude` and on `antigravity` and a switch of the engine, the service `engine` holds no
      process of the runtime that was stopped (`ps` in the service).
