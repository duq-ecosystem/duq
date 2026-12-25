# Tasks: node-lifecycle

- [ ] Bundle `voice/wake/*.onnx` into `Dockerfile`, exclude `*.onnx` in Sonar, and pass `DUQ_NODES_PORT` into `duq` container
- [ ] Extend `proto/duq/node/v1/node.proto` and `proto/duq/client/v1/client.proto` and regenerate Go/TS bindings
- [ ] Add migration `0017_node_invites.sql` and update `internal/nodes` and `internal/nodes/postgres`
- [ ] Implement `NodeService.Upgrade`, `NodeUpdateService.DownloadBinary`, `duq-node install --user`, `duq-node upgrade`, `duq-node uninstall`, and `link.Link.Disconnect`
- [ ] Implement `internal/nodes/manager`, built-in `nodes_*` tools, `/node-install/{token}` endpoints, `duq node --invite`/`--remove`, and `ClientService` handlers
- [ ] Update Mini App `Nodes`, `Add node`, and `Node detail` screens with tests

## Production verification

- [ ] Provision `laptop` via 1-command `curl -fsSL https://159.195.210.233/node-install/<token> | sh` on Denis's laptop, test rename preservation, `duq-node upgrade`, and ephemeral `test-node` removal on prod
