## 1. The service

- [x] 1.1 `node.proto`, `buf.yaml`, the generated code (D-1)
- [x] 1.2 The tests of `An accepted tunnel is told to the node`, `A tunnel with a wrong key is refused before it opens`, `A second tunnel of a name closes the first`; the dependency; D-2
- [x] 1.3 `internal/node` with the present tests of the node moved to it; D-3, D-4
- [x] 1.4 Every `Pipeline:` scenario of `openspec/specs/node-link/spec.md` still has its passing unit test

## 2. The rules

- [x] 2.1 D-5
- [x] 2.2 Build, linter, buf lint, govulncheck, unit tests, integration tests, the stack tests of `test/compose`, `openspec validate --all --strict`; the count of working code before and after

## 3. Production

- [x] 3.1 Deploy and verify on the production installation the scenario `The node is connected and switches the engine over the tunnel`
