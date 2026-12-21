## Decisions

- **D-1** `internal/secrets` gains `Channel(adapter)`, `Engine(adapter)`, `Node(name)`, `Connector(name)`,
  `OAuth(name)`, each returning `<kind>/<name>`. `cmd/duq/channel.go`, `internal/credentials/store`,
  `internal/nodes/link`, `internal/connectors/manager/vault.go` call them; their own functions and literals are
  gone, `link.SecretName` included.
- **D-2** `internal/nodes` gains `KeyHash(key string) string`, the body of `link.Hash`, which is gone.
- **D-3** `.golangci.yaml`: a forbidigo pattern, as the existing forbidden calls are written, refuses the literals
  `"channel/`, `"engine/`, `"node/`, `"connector/`, `"oauth/` outside `internal/secrets` and tests. If forbidigo
  cannot match a string literal, the scenario `The linter refuses a kind written elsewhere` is covered by the rule
  the executor reports instead of deciding.
