Each task of section 2 is one turn of the cycle: the scenario named becomes one test, the test is run, then only the
code that passes it and every earlier test is written. A replay of behaviour that already works passes on its first
run.

## 1. The recordings

- [x] 1.1 On the production installation, engine `antigravity`, Antigravity CLI 1.5.32: record by `strace` the cases
  `answer`, `load`, `lost`, `tool`, `card`, `terminated`, `terminated-thinking`, `failed`, as `design.md` states;
  remove `strace` and its traces from the server
- [x] 1.2 Write `internal/engine/antigravity/testdata/<case>.jsonl` (D-1), stripped as `design.md` states; `gitleaks`
  over the result

## 2. The replay and the contradicted facts (`internal/engine/antigravity`)

- [x] 2.1 `replay`, `replayed` (D-2), and `Pipeline: A recorded answer of the Antigravity runtime is the reply`:
  passes on the code as it was
- [x] 2.2 `Pipeline: A recorded session the runtime lost is built from the context` and `Pipeline: The runtime's
  chunks become reports`: pass on the code as it was
- [x] 2.3 `Pipeline: A recorded tool call of the Antigravity runtime is allowed and counted apart from the call after
  it`, `Pipeline: A recorded tool call that waits for the owner is answered, and so is the prompt after the
  approval`, and the two usage scenarios of `prompt-cache`: pass on the code as it was
- [x] 2.4 `Pipeline: A prompt the runtime ends while the model writes fails without the model's words`: the replay of
  `terminated` fails, the error ends with the model's words `… Mechanized rolling, withering, and drying—`; D-3:
  `failureMark`, and `call.answer` adds the last chunk only when it begins with the mark
- [x] 2.5 `Pipeline: A prompt without usage and without words is the bare error`, `Pipeline: A prompt without usage
  fails with the runtime's last words` and `Pipeline: The Antigravity runtime's failed request fails the call with
  its text`: the replays of `terminated-thinking` and `failed` pass
- [x] 2.6 D-4: `usage` no longer adds `CachedWriteTokens`; the tests whose stream a recording holds go from
  `antigravity_test.go`
- [x] 2.7 The delta of `runtime-contract` states the corrected text of the three requirements and the recorded
  numbers; its tasks 12.3 and 12.4 hold the evidence of the recordings

## 3. Checks

- [x] 3.1 Build, vet, linter, `go test -short -race -count=1 ./...`, `gitleaks`, `openspec validate --all --strict`

## 4. Production and the archive

- [x] 4.1 Deploy, and verify on the production installation: `A runtime ended while it answers is told without the
  answer's words`
- [ ] 4.2 Archive the change: `openspec-archive-change`
