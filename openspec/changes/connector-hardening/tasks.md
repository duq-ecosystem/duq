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

- [x] 4.3 The mark `not checked by Duq` in the search and on the card (scenarios of "A server Duq did not check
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

## 7. Review 2

- [x] 7.1 `tools.ObjectSchema` in `choose` and the bridge (scenario "A schema that is not an object is left out")
- [x] 7.2 `DUQ_CONNECTORS_DEFINITIONS_LIMIT` (scenario "The definitions of a server are bounded together")
- [x] 7.3 Removal serialized with a renewal; `drop` deletes the secrets whatever the store answered (scenarios "A
      renewal in flight when the connector is removed keeps no secret", "Two removals of one connector end cleanly")
- [x] 7.4 `shown` (scenario "A description cannot forge a search line")
- [x] 7.5 The mark follows the source; `Asks for:` lists only what the owner is asked (scenarios "A registry entry
      at a shipped address is not checked", "An address does not take a shipped name", "A fixed header is not asked
      for")
- [x] 7.6 The owner's key stays at the server's origin (scenario "The key never leaves the server's origin")
- [x] 7.7 The table of refused prefixes, the named timeouts (scenario "A special address is refused at the dial")
- [x] 7.8 A refresh keeps `off` (scenario "A refresh keeps an off tool off")
- [x] 7.9 The lock of `keeping` (scenario "Two calls read the kept token at once")
- [x] 7.10 No call prepared by an earlier version runs (scenario "A call not prepared is asked again")
- [x] 7.11 `test/integration`: a schema 8000 levels deep (scenario "The store keeps a deeply nested schema")
- [x] 7.12 A tool gone before its approved call (scenario "An approved call of a tool that is gone is a result")
