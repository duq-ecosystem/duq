## Decisions

- **D-1 The card is built where the other two are.** `Provider.removeCard` in
  `internal/connectors/manager/provider.go`, given as `Card` of the tool `connectors_remove`: it decodes the
  arguments as the tool does, reads the kept connector by `Manager.known`, and returns `Remove <title> — <address>`
  with the arguments as they were sent, or the refusal `notConnected(name)`. The line follows the card of
  `connectors_connect`, `Connect <title> — <address> (<transport>)`.

## Risks

None known.
