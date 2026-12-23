Each task of section 1 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail for
the reason expected, then only the code that passes it and every earlier test is written. `send-outcome` and
`foreign-text-framed` are archived before this change is.

## 1. A failed send closes its turn

- [x] 1.1 `Pipeline: An answer that did not arrive closes its turn and is told at the next call`: the test fails
  (the journal holds no `send.failed`, the answer is sent twice); D-1, D-2, D-3: `sendFailed`, `sendFailedData`,
  its handler and notice, the one case of `deliverAnswer`, `deliver` and `advance` without the outcome "did not
  arrive". The tests of `Pipeline: An answer that did not arrive is sent again before the next turn` and
  `Pipeline: A message of a long answer that did not arrive is the one sent again` are deleted with the requirement
- [x] 1.2 `Pipeline: An answer that cannot be sent closes its turn and the next turn runs`, as the delta words it:
  the test fails (the journal holds `answer.undelivered`); D-1: `refused`, the second notice
- [x] 1.3 `Pipeline: A failed message of a long answer tells the model how many arrived`, as the delta words it
- [x] 1.4 `Pipeline: No model call and no send follow a failed send` and `Pipeline: A Turn failed text that cannot
  be sent closes its turn`
- [x] 1.5 `Pipeline: A journal that holds answer.undelivered and send.failed is read at the start`
- [x] 1.6 `Pipeline: The model is told of the answer that was not delivered`: the test fails (the old notice); D-1: `answer.undelivered` read by the handler of `send.failed`, `undeliveredData` and `undelivered` go
- [x] 1.7 `Pipeline: A send cut short by the stop leaves the turn to the next start`, `Pipeline: An answer of
  three messages is recorded message by message`, `Pipeline: A start continues an answer from the message after
  the last recorded one` and `Pipeline: An answer the journal holds unsent is sent at the start` stay green

## 2. Checks and documents

- [x] 2.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `govulncheck`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [x] 3.1 Deploy, and verify on the production installation: `An answer that arrives at once leaves no
  send.failed`, `A long answer leaves one answer.part before its answer.delivered`
- [ ] 3.1.1 Left of 3.1: `Second message waits for the first`, `Core restart runs the interrupted turn again`, both
  unchanged by this change
- [ ] 3.2 Archive the change: `openspec-archive-change`
