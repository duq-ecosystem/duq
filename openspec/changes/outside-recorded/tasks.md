Each task of sections 1 to 3 is one turn of the cycle: the scenario named becomes one test, the test is run, then
only the code that passes it and every earlier test is written. A replay of behaviour that already works passes on
its first run.

## 1. The node's unit (`internal/node/host`)

- [x] 1.1 The unit of `/opt/my duq %h` given to systemd 255 raw and written by systemd's grammar, as `design.md`
  states; the unit it read without a defect kept as `testdata/odd-paths.service`
- [x] 1.2 `unitText` taken out of `InstallUnit` with the text as it was; `Pipeline: The node's unit names a path
  with a space and a percent sign as systemd reads it`: the test fails with the two paths raw; D-1

## 2. A usage update without counts (`internal/engine/antigravity`)

- [x] 2.1 `Pipeline: A usage update of the Antigravity runtime without its turn usage fails the step`: the test fails,
  the step is answered with a usage; D-2: `turnUsage` a pointer, `call.unread`, `errNoTurnUsage`, the case of
  `call.answer`
- [x] 2.2 The replays of the eight recordings stay green

## 3. The recordings of the Claude CLI (`internal/engine/claude`)

- [x] 3.1 The Claude Code CLI 2.1.335 run without a sign-in as the adapter runs it, for the cases `no-credential` and
  `lost`; `testdata/<case>.jsonl` written as D-3 states; `gitleaks` over the result
- [x] 3.2 `recorded`, and `Pipeline: A recorded session the Claude CLI does not have is replaced by a new one` and
  `Pipeline: The recorded stream of a Claude CLI that has no credential it accepts signs the engine out`: the two
  tests replay the recordings and pass on the code as it was; their lines written by hand go
- [x] 3.3 `Pipeline: A model call the Claude CLI repeats by itself is answered` (D-4) and `Pipeline: A line of the
  Claude CLI that is not JSON fails the step with the line`: pass on the code as it was

## 4. Checks

- [x] 4.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`, `gitleaks`,
  `openspec validate --all --strict`

## 5. Production and the archive

- [ ] 5.1 Deploy, and verify on the production installation: `The node installed again starts under its unit` and
  `A turn on the Antigravity engine is answered with its usage as before`
- [ ] 5.2 Archive the change: `openspec-archive-change`
