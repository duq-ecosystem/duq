# Tasks: node-user-titles

- [x] Add `title` field to `duq.node.v1.InfoResponse` and `duq.client.v1.NodeStatus` and regenerate bindings
- [x] Add migration `0015_nodes_title.sql` and `Record.Title` / `Store.SetTitle` in `internal/nodes` and `internal/nodes/postgres`
- [x] Add `--title` flag to `duq node` and `DUQ_NODE_TITLE` to `duq-node`, persisting `title` on `Info` accept without clobbering existing titles when empty
- [x] Surface `NodeStatus.title` and `title`-based voice node channels in `ClientService.GetStatus` and the Mini App
- [x] Use stateful `OpusFrameDecoder` per `BareVoiceSession` in `duq-voice`

## Production verification

- [ ] Set `DUQ_NODE_TITLE=Ноутбук` on the laptop node, rebuild `duq-node`, restart `duq-node.service`, and verify `nodes.title = 'Ноутбук'` on prod
