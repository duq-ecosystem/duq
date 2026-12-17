## 1. Tests

- [x] 1.1 `shown`: every scenario of `An answer that is the marker sends nothing` and `An answer with other text is
      sent without its marker line`, a normal answer, and a leading marker line followed by the marker again (D-1)
- [x] 1.2 The system text contains the marker of the constant (D-2)
- [x] 1.3 Folding: `answer.withheld` closes the turn; the context holds the input and the model's `NO_REPLY`, and the
      session is kept (D-3, D-4)
- [x] 1.4 `A silent answer needs no channel`: a channel whose sends fail, the journal ends with `answer.withheld` (D-3)

## 2. Code

- [x] 2.1 `internal/agent/silence.go`: `silence` and `shown` (D-1)
- [x] 2.2 `internal/agent/system.md`, `agent.go`: the system text with the marker from the constant (D-2)
- [x] 2.3 `internal/agent/events.go`, `agent.go`: `answer.withheld`, `turn.text` with whether it is sent, `deliver`
      (D-3)
- [x] 2.4 `AGENTS.md`, `docs/capabilities.md`: the row of `internal/agent`, the row of `chosen-silence`

## 3. Checks

- [x] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [ ] 3.2 Pull request, merged by rebase when `ci` of its commit is green

## 4. Production (by a person in the real Telegram)

- [ ] 4.1 Every scenario of `chosen-silence` that names a running core: a bare command the channel does not declare, a message the model chooses
      not to answer, a normal message, and the journal of each (`Silent turn is recorded`)
