## 1. The adapter

- [ ] 1.1 The tests of `Long answer is split at a line break`, `Long line is split at the limit`, `A code block cut by a split is a code block in both messages`; D-1
- [ ] 1.2 The test of `Pipeline: A text is sent as its Markdown`; D-2
- [ ] 1.3 The tests of the three `Pipeline:` scenarios of the thinking and of `The final message is the rich message of the draft's answer`, `The draft of a long answer is its first message`; D-3
- [ ] 1.4 The test of `Pipeline: A card longer than one message is sent in parts with the buttons under the last`; D-4
- [ ] 1.5 D-5; `AGENTS.md`, `docs/architecture.md`, `.golangci.yaml`
- [ ] 1.6 Build, linter, unit tests, integration tests, `openspec validate --all --strict`; the count of working code before and after

## 2. Production

- [ ] 2.1 Deploy and verify first `A draft with an open mark is shown`, then every scenario of the delta that is not `Pipeline:`
