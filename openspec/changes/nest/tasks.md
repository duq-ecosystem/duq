# Tasks: nest

- [ ] Add `proto/duq/nest/v1/nest.proto`, deprecate `NodeService.SwitchEngine` and `NodeStatus.local`, add `NestStatus`, and regenerate Go/TS bindings
- [ ] Implement `internal/nest` (`nest.go`, `nesttest`, `link`, `daemon`, `host`) and update `internal/secrets`, `internal/programs`, and `internal/api` (`GET /nest`)
- [ ] Remove `SwitchEngine` and `local` server-node logic from `internal/node`, `internal/nodes`, `internal/nodes/manager`, `internal/client`, `cmd/duq-node`, and `cmd/duq/node*`
- [ ] Wire `duq nest`, `DUQ_NEST_PORT`/`DUQ_NEST_ADDR`/`DUQ_NEST_KEY`, `deploy/compose.yaml`, `deploy/.env.example`, and `internal/install` (`duq-nest.service` + legacy `duq-node.service` retirement)
- [ ] Update Mini App (`EngineScreen` nest status, `HomeScreen` offline alert, remove `local` node handling) and rebuild `internal/webapp/dist`
- [ ] Update `.golangci.yaml`, `docs/architecture.md`, `AGENTS.md`, OpenSpec deltas, and full unit/integration/compose tests

## Production verification

- [ ] Deploy to production (`159.195.210.233`), verify `duq-nest.service` active, legacy server `duq-node.service` retired, `GET /health` and `GET /nest` return `200`, `nodes` table holds only client devices (`laptop`), and upgrade `laptop` `duq-node`
