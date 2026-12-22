## 1. Gaps in flight

- [x] 1.1 G-1: `port-purity` lands `internal/channel/adapter`; the port imports the standard library alone
- [x] 1.2 G-2: `install-app` deletes `Install.OldOwner` and the registry's import in `internal/install`
- [x] 1.3 G-3: `agent-runner` lands `internal/channel/channeltest` and `Inbound.Words`

## 2. Gaps no change covers

- [x] 2.1 G-4: `ApprovalStatus` and its constants move from `internal/channel` to `internal/agent`
- [x] 2.2 G-5: `telegram.go` is cut into `adapter.go`, `telegram.go`, `receive.go`, `pairing.go`, `send.go`
- [x] 2.3 G-6: one statement of the adapter's configuration; the button's data parsed by `strings.CutPrefix` and `strings.Cut`
- [x] 2.4 G-7: one table per function in the adapter's tests
- [x] 2.5 G-8: the import rules of the channel packages in `.golangci.yaml`, `channeltest` with its strict rule `channel-double`
- [x] 2.6 G-9: the tests of the link without assertion helpers

## 3. Production and archive

- [ ] 3.1 Verify on the production installation every scenario of the three deltas that is not `Pipeline:`, and the two requirements of `Not known from the code`
- [ ] 3.2 Archive, after the order of `Changes in flight that touch the same requirements`
