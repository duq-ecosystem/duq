## 1. The linters

- [x] 1.0 Record the count of code lines (no blank, no comment lines) of every package's non-test, non-generated Go files before the first edit
- [x] 1.1 Enable in `.golangci.yaml` the linters of D-1 and the formatter `goimports`; turn on the default checks of `gocritic`; remove the repository-wide exclusions of `gosec` G204, G304, G702–G704 and mark each call with `//nolint:gosec` and its reason
- [x] 1.1.1 SonarQube Cloud analyses every pull request by the automatic analysis of its GitHub application (D-5), and its check `SonarCloud Code Analysis` is a required check of `master`
- [x] 1.2 Fix every issue the newly enabled linters report, in the place it originates


## 2. internal/engine/native

- [x] 2.1 native.go:181-186: `toolCallArgs` copies whatever the model sent into `dialog.Part.Arguments`. If that is not valid JSON, `json.Marshal` fails at agent.go:390, the runner stops, and the turn runs again on every restart, failing the same way each time (fail-fast is violated at the source). Fix: D-2, the model is answered with a tool error and the part holds the text as a JSON string.
- [x] 2.2 native.go:413: `case "tool_calls"` can never run, because `step` never passes that finish reason to `reply`. The `Usage` that `reply` builds is overwritten at :204, and the nil branch of `addUsage` is also dead. Fix: delete them.
- [x] 2.3 native.go:62 and :515: the local `call` hides the package function `call`, which takes 7 parameters. `models` (:543) is named like the `models` package but actually checks a key. Fix: rename them (for example `do` and `checkKey`) and pass a request struct.
- [x] 2.4 native.go:119-122: the callback assigns the outer `err`. Fix: use a local variable.
- [x] 2.5 native.go:309-310: `+=` on every chunk is quadratic. Fix: `strings.Builder`.
- [x] 2.6 native.go:140 against mcpbridge/bridge.go:29: the default for an empty schema is `{}` here and `{"type":"object"}` there, one rule with two sources. Fix: keep one.

## 3. internal/engine/antigravity

- [x] 3.1 runtime.go:74, 99, 140: `stdoutR` is never closed (the ACP SDK closes nothing), so every restart of the runtime leaks a file descriptor. Fix: close it in `stop` after `exited`.
- [x] 3.2 antigravity.go:343-353 and :569-583: the agent header is written twice, `"duq"` is a literal next to the `agentName` constant, and YAML is quoted with Go's `%q`. Fix: one template.
- [x] 3.3 runtime.go:290-297: this repeats `call.message()`, and `if c.text.Len() > 0` (:295) is always true. Fix: reuse `message()`.
- [x] 3.4 runtime.go:250-257: `prompt` takes six parameters, one of them the `takeParts` callback. Fix: return the reply and merge the parts in the caller.
- [x] 3.5 runtime.go:375-379 against claude/process.go:328: the MCP tool prefixes have two sources. Fix: export them from mcpbridge.
- [x] 3.6 runtime.go:348-350: the `missing` text can be derived from `kind`. Fix: format it inside `selectOption`.

## 4. internal/engine/claude

- [x] 4.1 claude.go:23, antigravity.go:363, native.go:25: `errToolRejected` tells the owner "tools are not available yet", which has been false since tools shipped. Fix: the text of D-2, one constant in `internal/engine`.
- [x] 4.2 process.go:479-488 and mcpbridge/bridge.go:57: since Go 1.24 `rand.Read` never fails, so these error paths are dead. Fix: drop the error paths.
- [x] 4.3 process.go:376-401 and :491-499 against runtime.go:74-121; claude.go:118-126 against antigravity.go:433-441; process.go:452-457 against antigravity.go:591-599: process start, `logStderr`, the timeout wrapper and the private-file write are each duplicated (beyond the known `prepareTools`/`takeParts`). Fix: one shared helper each.
- [x] 4.4 process.go:336: `process` keeps the whole `engine.Config` only for `Log`. Fix: keep `*slog.Logger`.
- [x] 4.5 signin.go:41-48 and :272-275: the token alphabet has three sources, and `FindString(x) == x` stands in for an anchored match. Fix: one anchored regexp.

## 5. internal/engine/mcpbridge

- [x] 5.1 bridge.go:168-173: the `Serve` error is thrown away by an `if` whose body just returns. Fix: keep the error and return it from `Close`.
- [x] 5.2 bridge.go:219-233: a core error from the provider (gate, `Prepare`, store) becomes a tool error and the step goes on. The native and remote adapters fail the step instead (A-11, fail-fast). Fix: keep the error and fail the step in the adapter.
- [ ] 5.3 bridge.go:63, :83, :43-49: the `"1.0.0"` version is a magic value, `Handler` is exported only for tests, and the fields `server`/`srv` are easy to confuse. Fix: use the build revision, unexport `Handler`, rename the fields. — dropped: `handler` and the fields are done; the build revision needs `internal/version`, which the depguard rule `engine-mcpbridge` forbids

## 6. internal/engine/remote and proto/

- [x] 6.1 remote.go:178-201 and engine.proto:9, :37, :70: the `Step` RPC with `StepRequest`/`StepResponse` is dead, since `Client` uses only `Run` (rule against dead code). Fix: remove them and record the removal in buf `breaking`.
- [x] 6.2 remote.go:269-274: `sendBestEffort` has an `if` that does nothing, `getSendErr` has a Get prefix, and the `done` flag (:250) does nothing because it is checked only between `Recv` calls, which block. Fix: simplify all three.
- [x] 6.3 remote.go:390-428: `kindOf` and `named` are two tables of one mapping. Fix: one table.
- [x] 6.4 remote.go:224-226: `Watch` makes a blocking `stream.Send`, which breaks the port's rule that `Watch` "must not block". Fix: send from a goroutine fed by a one-slot latest-value channel.
- [x] 6.5 engine.proto: the RPCs have no comments, and the service comment says "Engine". Fix: comments. (`type` and `role` stay strings, D-3.)

## 7. internal/engine (port)

- [x] 7.1 engine.go:154-159 and :192-195: `Save`, `Remove` and the `Terminal` fields have no doc comments. Fix: document them.
- [x] 7.2 engine.go:199 and tools/tools.go:390: these error types are named `Refusal`, against Go's `FooError` naming. Fix: `RefusalError`.

## 8. internal/tools

- [ ] 8.1 tools.go: the rule of a schema cites an SDK's file and version inside the port. Fix: state it as the port's contract with its own constant; `mcpbridge`'s test proves its SDK takes everything the contract takes (D-3). — dropped: subject absent: tools.go states no schema rule
- [ ] 8.2 tools.go:330 and :356-366: `ObjectSchema` is a noun naming a check, and `fits` copies the map values into a slice. Fix: `ValidateSchema`, and iterate the map directly. — dropped: subject absent: no ObjectSchema or fits in tools
- [x] 8.3 approval.go:465, :485, :493, remote.go:138, toolstest/memory.go:86, :122: the `"unknown tool %q"` text has six sources. Fix: one constructor.

## 9. internal/approval

- [x] 9.1 approval.go:506: a nil recorder or ID function is only found at call time. Fix: require them in `ForTurn`.

## 10. internal/agent

- [x] 10.1 agent.go:145-158: Start's doc comment sits above `defaultApprovals`, so `Start` is undocumented. Fix: move the comment.
- [x] 10.2 agent_test.go:15 and :37-50 (and 4 more test files): the tests import the `telegram` adapter, which AGENTS.md "Never" and A-3 forbid. Fix: an in-memory channel in a `channeltest` package, which would also merge `plainChannel`, `approvalChannel` and `choiceChannel`.
- [x] 10.3 approval.go:247-253: this repeats `defaultApprovals` (agent.go:150). Fix: call `approvalsFor(a.defaultChannel)`.
- [x] 10.4 approval.go:156-169: `foldApprovalEvent` returns `(bool, error)` only to dispatch. Fix: put its cases in the switch of `apply`.
- [ ] 10.5 events.go:185-194: `fold` handles `unknownKind` separately only to change the message. Fix: drop that branch. — dropped: the archived spec input-types fixes the text `event 7: unknown input kind "reminder"`, which the branch makes
- [x] 10.6 events.go:171-182: `cut` indexes `turns[len-1]` on a slice that can be empty, relying on an unstated invariant. Fix: return an error for an empty context.
- [ ] 10.7 agent.go:416: `compact` takes two contexts. Fix: pass only `call`, plus a ctx-ended flag. — dropped: compact appends through ctx after call may be cancelled by a failed draft; a flag would be a new mechanism
- [x] 10.8 live.go:324 and events.go:50: the error types `errDraft` and `unknownKind` are named like sentinels. Fix: `draftError` and `unknownKindError`.
- [x] 10.9 silence.go:475: a hand-written prefix check. Fix: `strings.Cut(answer, "\n")`.
- [x] 10.10 connect.go:517: `Tell` puts the whole text, which includes sign-in links, into the error that gets logged. Fix: leave the text out.

## 11. internal/models

- [x] 11.1 models.go:559-582: each level name is written twice, as a constant and as a JSON tag, and `Model(level, engine string)` takes two strings that are easy to swap. Fix: decode into a map keyed by a `Level` type.

## 12. internal/credentials/file

- [x] 12.1 file.go: the `write` helper is not needed. Fix: inline it. (The package keeps its name, D-3.)

## 13. Tests, all packages

- [x] 13.1 `t.Parallel` is missing or partial in agent `events_test`, `live_test` and `silence_test`, in `models_test`, in antigravity `runtime_test` and `antigravity_test`, in claude `process_test` (2 of 13), in `signin_test` (5 of 8) and in `native_test` (13 of 17). Separately, the `missing` constant is declared twice in toolstest/contract.go:179 and :201. Fix: add `t.Parallel` everywhere and declare the constant once.

## 14. cmd/duq

- [x] 14.1 `engine_test.go:104`: `runCoreWith(t,…)` runs in a goroutine and can reach `t.Fatal` there (testing docs). Fix: build the values on the test goroutine and call `run` directly.
- [x] 14.2 `core.go:237` vs `:362`: `signIns` gets `s.tell`, which dereferences `s.agent`, and `s.agent` is set only later in `run` (hidden temporal coupling). Fix: build the agent first, or pass it in.
- [x] 14.3 `core.go:41,55`, `engine.go:28-31,69`: the `DUQ_ENGINE*` tags are declared three times and copied across by hand (one constant, one source). Fix: embed `RuntimeConfig`.
- [x] 14.4 `signal.NotifyContext` is repeated six times (`core.go:193`, `engine.go:56,100`, `login.go:68`, `pair.go:104`, `healthcheck.go:18`). Fix: create it once in `run`.
- [x] 14.5 `credential.go:83-98`, `login.go:101-112`, `pair.go:129-144`, `node.go:39-50`: the same DSN → sealer → open-database sequence appears four times (DRY). Fix: one helper.
- [ ] 14.6 `node.go:35`: the key length `64` is a literal here, and `cmd/duq-node/node.go:43` and `install/config.go` have their own sources. Fix: share one constant. — dropped: cmd/duq and cmd/duq-node share nodes.KeyDigits; install cannot import internal/nodes under the depguard rule install
- [ ] 14.7 `core.go:39,63,79`, `pair.go:159`: config types are exported inside `package main` (needless export). Fix: unexport them. — dropped: env v11 skips unexported embedded types
- [x] 14.8 `login.go:94`: it returns non-zero values together with a non-nil error (Code Review Comments). Fix: return zero values with the error.
- [x] 14.9 `credential_test.go:35`, `node_test.go:38,50`: "no secret" is asserted only by `err == nil`. Fix: check `errors.Is(err, secrets.ErrNotFound)`.

## 15. cmd/duq-node, internal/nodes/link, internal/environment

- [x] 15.1 `internal/environment/environment.go:19-28`: from env's aggregate error only the first `ParseError` is kept and every other one is dropped. Fix: rename each error in the aggregate and keep them all.
- [x] 15.2 `cmd/duq-node/node.go:122-140`: a frame of unknown kind is ignored ("raise on an unexpected condition"). Fix: add a `default:` that returns an error.
- [x] 15.3 `internal/nodes/link/link.go:197-210`: a result with an unknown kind or an unknown request ID is dropped silently. Fix: return an error so the stream ends.
- [x] 15.4 `link.go:157`: a duplicate request ID overwrites the earlier waiter. Fix: refuse it.
- [x] 15.5 `link.go:164`: the `Send` error is replaced by `errDisconnected`, so the cause is lost. Fix: wrap it.
- [x] 15.6 `cmd/duq-node/node.go:107`: six parameters, one of them a `*bool` that is changed for the caller (hidden temporal coupling). Fix: a small struct with a method.
- [x] 15.7 `cmd/duq-node/install.go:51`, `ready.go:11`: `exec.Command` and `net.Dial` take no context (noctx). Fix: use `CommandContext` and `DialContext`.
- [x] 15.8 `cmd/duq-node/install_test.go:98`: `want ""` makes `strings.Contains` always true, so the test checks nothing. Fix: assert the error text.

## 16. internal/migrations, journal, identity, version

- [ ] 16.1 `migrations/0004_connector_tools_schema.go:21-42`: rows are closed by hand on each path and `rows.Err()` is never checked. Fix: `defer rows.Close()` and check `rows.Err()`. — dropped: subject absent: no migration 0004
- [ ] 16.2 `migrations/0004_connector_tools_schema.go:17`: an empty down function is registered, although the doc says the migration has no down. Fix: pass `nil`. — dropped: subject absent: no migration 0004
- [x] 16.3 `identity/postgres/postgres.go:55`, `journal/postgres/postgres.go:61`: `RowToStructByPos` ties the SELECT column order to the order of the port's struct fields. Fix: scan the fields explicitly.
- [x] 16.4 `journaltest/journal.go:30-34`: the in-memory journal accepts a duplicate origin within one batch, which Postgres refuses (the double diverges from the adapter). Fix: refuse it and add a contract case.
- [x] 16.5 contract suites are named `Contract` in two packages and `Run` in two, constructors are `New` and `NewMemory`, and `t.Helper` is missing (consistency). Fix: one naming scheme, and add `t.Helper`.
- [x] 16.6 `version/version.go:25`: `Version` is a mutable exported package variable. `:108-115`: hand-written comparison. Fix: an accessor, and `slices.Compare`.

## 17. internal/channel/telegram

- [x] 17.1 `telegram.go:369-370`: the input is sliced with `[:e.Length]` and `[1:]` without bounds checks, so it can panic. Fix: check `1 <= e.Length <= len(units)`.
- [x] 17.2 `telegram.go:303`: a `+10` second grace period is a magic timeout written in code (AGENTS: timeouts come from configuration). Fix: the variable `DUQ_TELEGRAM_POLL_GRACE` of D-2.
- [x] 17.3 `telegram.go:251-256`: it returns a filled `Peer` together with an error. Fix: return the zero `Peer` with the error.
- [ ] 17.4 `approval.go:94`: the `status` parameter is unused (unparam). Fix: drop it from the port. — dropped: the archived spec telegram-text-turn has ResolveApproval mark the message `approved` (scenario of the approval card); dropping the status needs a MODIFIED requirement in the delta
- [x] 17.5 `approval.go:56`: boolean parameter. Fix: pass the constant.
- [x] 17.6 `telegram.go:31`: `PollTimeout int` holds seconds. Fix: use `time.Duration`.
- [x] 17.7 the API-error `errors.As` block appears five times, and the UTF-16 length is computed three different ways. Fix: one helper for each.
- [x] 17.8 `draft.go:284`: `return nil, nil` (the nilnil idiom). Fix: return an explicit ok flag.
- [x] 17.9 `channel.go:132`: the field `Pairing *Install` shares its name with the `Pairing` interface. Fix: rename it `Install`.
- [x] 17.10 `telegram_test.go:196`: the test passes even if `PollTimeout` and the draft limits are dropped. Fix: assert that the values reach `Config`.

## 18. internal/install, install/screen

- [x] 18.1 `deploy.go:95-106`: the container is leaked when `docker cp` fails. The same leak is at `scripts/install.sh:41-43` and `test/compose/install_test.go:94-106`. Fix: remove it in a `defer` (in the script, a `trap`).
- [x] 18.2 `switch.go:80`: `context.Background()` is used instead of the caller's `ctx`. Fix: pass `ctx` through.
- [x] 18.3 `switch_test.go:64-161`, `config_test.go:35,49,71`, `public_test.go:12`: these tests name specific adapters, which AGENTS forbids. Fix: iterate `registry.Names()`.
- [ ] 18.4 `public.go:35-60`: `publicURL` writes the edge choice as a side effect, and `publicEdge` depends on it having run. Fix: return the choice as a value. — dropped: the finders give one value per variable; returning the edge from publicURL needs a second kind of finder, more code
- [x] 18.5 `deploy.go:55-56`: the variable names are literals although `keyNodeName` exists. Fix: use the constants.
- [ ] 18.6 `deploy.go:137`: `http.DefaultClient` is hard-wired, so it cannot be unit-tested. Fix: inject a `RoundTripper`. — dropped: injecting a RoundTripper adds an option and its wiring; the deployment is tested by test/compose
- [x] 18.7 `config.go:152`: the `crypto/rand.Read` error check is dead since Go 1.24. Fix: drop the branch.
- [ ] 18.8 `engine.go:97`, `screen.go:94,102,110`: these read `os.Environ()` directly. Fix: use `Options.Env`. — dropped: Options.Env is a lookup and cannot give the whole environment a child process and the colour profile take; a list beside it would be a second source
- [x] 18.9 `plain.go:138-146`: after cancellation the reader goroutine stays blocked and can race the next `ask` on the shared reader. Fix: one long-lived reader goroutine.
- [x] 18.10 `screen.go:27`: `Dialogue` and four constructors are exported needlessly. Fix: unexport them.

## 19. deploy, scripts, workflows

- [ ] 19.1 `compose.yaml:165`: `${DUQ_PUBLIC_HOST?}` accepts an empty host under the `edge` profile. Fix: use `:?`. — dropped: `:?` breaks every installation without the edge, where DUQ_PUBLIC_HOST is empty
- [x] 19.2 `compose.yaml`: no service drops capabilities. Fix: `cap_drop: [ALL]` and `security_opt: [no-new-privileges:true]` on every service that still passes `test/compose` with them, and for a service that does not, the capabilities it needs named one by one. (No `read_only`, no resource limits, D-3.)
- [ ] 19.3 `/opt/duq/engine/runtime`, `/var/lib/duq/engine`, `:8080`, `:9091` are each repeated (one source). Fix: YAML anchors. — dropped: the two paths are anchored already; a port is part of a longer string, which a YAML anchor cannot hold
- [x] 19.4 `Dockerfile:10`: no `-trimpath`. Fix: add it.
- [x] 19.5 `ci.yaml:135-136`: the ssh command lives in an unquoted string `$S` and relies on word splitting (shellcheck SC2086). Fix: a bash array.
- [x] 19.6 `environment.yaml:208`: runs `go mod download` with the runner's unpinned Go. Fix: run it in the pinned image.

## 20. test/integration, test/compose

- [x] 20.1 `test/compose/install_test.go:113,139,166`: the pty file descriptors are never closed on a `Fatal` path, and the goroutine at `:78` can call `t.Error` after the test has ended. Fix: `t.Cleanup` closes both sides.
- [x] 20.2 `main_test.go:88`, `programs_test.go:77`, `test/compose/compose_test.go:61`: `exec.Command` without a context. Fix: `CommandContext(t.Context())`.
- [x] 20.3 `core_test.go:8-41`, `connectors_test.go:50-52`: the configuration values are copied by hand (one source). Fix: derive them from `deploy.EnvExample`.
- [x] 20.4 `test/compose`: the `.env` rewrite loop is copied five times, and the three Ctrl-C tests repeat the same setup (DRY). Fix: shared helpers.
- [x] 20.5 `telegram_test.go:12`: a unit-level check placed in the integration tests. Fix: move it next to the adapter and use a failing `RoundTripper`.
- [x] 20.6 `deploy/compose_test.go:148`, `test/compose/compose_test.go:287`, `cmd/duq-node/link_test.go:286`: these guard removed history (NATS) and pass whatever the code does. Fix: delete them.


## 21. The specs and the rules

- [x] 21.1 The spec delta of this change holds, as MODIFIED requirements copied whole from `openspec/specs/` with only the sentence of D-2 replaced, every requirement that quotes the old text of a rejected tool (`telegram-text-turn`, `architecture` twice, `engine-native`)
- [x] 21.2 `AGENTS.md`, `docs/architecture.md`, `deploy/.env.example` state what changed
- [x] 21.3 Build, linter with `0 issues`, unit tests, integration tests, `test/compose`, `govulncheck`, `buf lint` and `buf breaking`, `openspec validate --all --strict`
- [ ] 21.4 The count of 1.0 again: the total is smaller than before; the pull request holds the table of every package before and after
- [x] 21.5 SonarCloud's findings: `cmd/duq/core.go` and `internal/engine/antigravity/runtime.go` derive the context that outlives `ctx` with `context.WithoutCancel` instead of a background one; `build/ci/Dockerfile` installs OpenSpec with `--ignore-scripts`

## 22. Production

- [ ] 22.1 Deploy and verify on the production installation every scenario of this change without `Pipeline:`, and once more a text turn, an approval card, `/engine`, `/connectors` on each engine
