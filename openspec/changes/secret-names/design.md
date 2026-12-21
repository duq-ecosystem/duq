## Decisions

- **D-1** `internal/secrets` gains `Channel(adapter)`, `Engine(adapter)`, `Node(name)`, `Connector(name)`,
  `OAuth(name)`, each returning `<kind>/<name>`. `cmd/duq/channel.go`, `internal/credentials/store`,
  `internal/nodes/link`, `internal/connectors/manager/vault.go` call them; their own functions and literals are
  gone, `link.SecretName` included.
- **D-2** `internal/nodes` gains `KeyHash(key string) string`, the body of `link.Hash`, which is gone.
