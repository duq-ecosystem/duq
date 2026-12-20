## 1. The core keeps running

- [x] 1.1 `choose`: what cannot be kept is left out (scenario "A definition with a NUL character is left out");
      `test/integration` (scenario "The store keeps what the manager gives it")
- [x] 1.2 `0003_events_json.sql`, the contract suite of the journal (scenarios "The journal keeps a NUL character",
      "A result with a NUL character is journaled")
- [x] 1.3 `registry`: an entry the store cannot keep is not offered (scenario "A registry entry with a NUL character
      is not offered")

## 2. Addresses

- [x] 2.1 `connectors.Address` in `resolve` (scenario "An address that is not one is refused")
- [x] 2.2 `cmd/duq/outside.go`: the dialer of the connectors and the registry (scenario "A private address is
      refused at the dial")
- [x] 2.3 The dialer of the connectors: the timeouts of net/http's default dialer, no proxy, the shared address space
      refused; every request of a sign-in goes through the given transport

## 3. Bounds

- [x] 3.1 The four variables, `choose`, `Client.Call`, the bounded body (scenarios of "What a server sends is
      bounded"); `deploy/.env.example`
- [x] 3.2 `Left out:`, the text of a connection, the errors of a server and the registry, the cut at a character's
      boundary, the registry's body and search line (the further scenarios of "What a server sends is bounded")

## 4. Cards and names

- [x] 4.1 `tools.Tool.Prepare`, the gate, the three cards (scenarios of "A card shows what will happen…")
- [x] 4.2 `name.go` (scenario "A registry server does not take a shipped name")

- [ ] 4.3 The mark `not checked by Duq` in the search and on the card (scenarios of "A server Duq did not check
      is told as one")

## 5. Time, sign-in, states, headers

- [x] 5.1 `begin` and the registry within the timeout (scenarios of "A connector command does not hold the
      conversation")
- [x] 5.2 `Remove`, `session`, the renewal, the callback (scenarios of "A sign-in ends cleanly")
- [x] 5.3 `Store.SetState` by name, the refresh in one transaction: the stores, the contract suite (scenario "A
      state set during a refresh lands on its tool")
- [x] 5.4 Two placeholders (scenario "Two placeholders are refused")

## 6. Documents and checks

- [x] 6.1 `docs/architecture.md`, `AGENTS.md`
- [x] 6.2 `go build ./...`, the linter, `go test -short -race -count=1 ./...`,
      `go test -race -count=1 -p 1 ./test/integration/...`, `openspec validate --all --strict`
- [ ] 6.3 After the deployment: scenarios "The owner sees where a connection goes", "Duq tells that a server of the registry is not
      checked" and "The core does not reach its
      own network for a server" in the real Telegram
