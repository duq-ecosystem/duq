## 1. The engines

- [x] 1.1 `engine.Message` with the test of the scenario `Pipeline: The model's message is built by one function`; the three adapters use it (D-1.1)
- [ ] 1.2 The transcript, the remote engine, the native adapter and the method of `dialog.Message` (D-1.2 to D-1.5)

## 2. The agent and the connectors

- [ ] 2.1 The fields of an approval, with the test of the scenario `Pipeline: A requested approval keeps its keys in the journal` (D-2.1)
- [ ] 2.2 The batch, the limits, the header, the shipped server, the tools of a server, `hostName` (D-2.2 to D-2.7)

## 3. The programs and Telegram

- [ ] 3.1 D-3.1 to D-3.6

## 4. The shared types

- [ ] 4.1 `environment`: the tag `positive`, with the test of the scenario `Pipeline: A variable that must be above zero is refused where it is read` (D-6.8)
- [ ] 4.2 `atomicfile.Write`, with the test of the scenario `Pipeline: A replaced file is whole or untouched`; its three callers (D-6.7)
- [ ] 4.3 `engine.Kept`, `engine.ErrClosed`, `engine.Timed` with its stop, `Bridge.Taken` (D-6.1, D-6.2)
- [ ] 4.4 `dialog.TextMessage`, `decode`, `Tool.Schema`, the known connector, the JSON secret, `nodes.ValidKey`, the programs (D-6.3 to D-6.6, D-6.9, D-6.10)

## 5. The rules

- [ ] 5.1 The rows of `AGENTS.md` that name a changed or removed thing
- [ ] 5.2 Build, linter, unit tests, integration tests, `openspec validate --all --strict`; the count of working code is at least 300 lines below the count before

## 6. Production

- [ ] 6.1 Deploy and verify on the production installation the scenario `The owner talks to Duq and approves an action as before`
