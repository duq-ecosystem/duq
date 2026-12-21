## 1. The agent

- [x] 1.1 The test of `Pipeline: An input of an unknown kind is refused`, green on the code as it is; the table of kinds (D-1)
- [x] 1.2 `approvals.decide` (D-2)
- [ ] 1.3 The test of `Pipeline: A turn that ends without a step is written in one append`; the one start of a turn (D-3)
- [ ] 1.4 `origin` (D-4)

## 2. The Telegram adapter

- [ ] 2.1 The test of `Pipeline: A long text with choices is cut as an answer is`; `SendChoices` through `send`; `plain` in the draft (D-5)

## 3. The rules

- [ ] 3.1 The rows of `AGENTS.md` of `internal/agent` and `internal/channel/telegram`
- [ ] 3.2 Build, linter, unit tests, integration tests, `openspec validate --all --strict`; the count of working code before and after

## 4. Production

- [ ] 4.1 Deploy and verify on the production installation the scenario `The owner approves, lets an approval lapse and chooses an engine as before`
