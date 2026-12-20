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

- [x] 7.1 `tools.ValidateSchema` in `choose` and the bridge (scenario "A schema that is not an object is left out")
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
- [x] 7.11 `test/integration`: a schema 8000 levels deep (scenario "The store keeps the deepest schema Go decodes")
- [x] 7.12 A tool gone before its approved call (scenario "An approved call of a tool that is gone is a result")

## 8. Review 3

- [x] 8.1 `tools.ValidateSchema` by the bridge's SDK; `0004_connector_tools_schema.sql` (scenarios
      "A schema the bridge's SDK refuses is left out", "A kept tool no engine takes is deleted")
- [x] 8.2 A zone, Teredo (scenarios "A zoned address is refused", "An address with a zone is not one")
- [x] 8.3 `told` by `Shown` (scenario "An error is told on one line")
- [x] 8.4 ASCII addresses (scenario "An address that is not ASCII is refused")
- [x] 8.5 `Left out:` of a refresh; an `off` tool is never removed (scenarios "A refresh names what it left out",
      "An off tool that leaves and returns stays off")
- [x] 8.6 A taken name is refused (scenario "A taken name is refused")
- [x] 8.7 A header name that is not a token (scenario "A header name that is not a token is not offered")
- [x] 8.8 The key under the lock, a vanished connector, `origin` (scenarios "A removal leaves no key", "A connector
      that vanishes is told", "An origin is compared as a host")
- [x] 8.9 `test/integration`: a schema 10000 levels deep (scenario "The store keeps the deepest schema Go decodes")

## 9. Review 4

- [x] 9.1 `tools.ValidateSchema` by the bridge's SDK alone, its depth bound (scenario "A schema the bridge's SDK
      refuses is left out")
- [x] 9.2 The Go migration `0004_connector_tools_schema.go` (scenario "A kept tool no engine takes is deleted")
- [x] 9.3 A server without a usable name (scenario "A server without a name is refused")
- [x] 9.4 Zl and Zp (scenario "A line or paragraph separator is not shown")
- [x] 9.5 `Key` under the lock; the locks are kept (scenario "Two keys at once keep both headers")
- [x] 9.6 An off tool is not gone (scenario "A refresh does not name an off tool gone")

## 10. Bounds of what Duq reads and offers

- [x] 10.1 The reading of a server's tools stops past its bounds (scenarios "The reading of a server's tools stops
      past the bound of tools", "The reading of a server's tools stops past the bound of bytes")
- [x] 10.2 An authorization link Duq does not give ends the sign-in (scenario "A sign-in link Duq does not give ends
      the sign-in")
- [x] 10.3 A registry entry too long is not offered (scenario "A registry entry too long is not offered")

## 11. Review 5

- [x] 11.1 No lock across a renewal; one renewal in flight per connector; every wait ends with its context (scenarios
      "A renewal that stalls holds nothing", "A wait for a connector's lock ends with its context")
- [x] 11.2 The bounds of a registry entry's headers (scenario "A registry entry whose headers pass their bounds is not
      offered")
- [x] 11.3 An authorization link by `public.Link` (scenario "A sign-in link Duq does not give ends the sign-in")
- [x] 11.4 The bound of pages of a server's tools (scenario "The reading of a server's tools stops past the bound of
      pages")
- [x] 11.5 A grant kept and used for its address only (scenarios "A grant of another address is not used", "A
      sign-in of a connector kept again keeps nothing for it")
- [x] 11.6 The arguments of a managing tool read once (scenario "Wrong arguments are named")
- [x] 11.7 One refusal type `tools.RefusalError`, told by `answer` at the command and at the end of a sign-in;
      `tools.ValidateSchema`; the flaw of an address told in `texts.go`
- [x] 11.8 The connectors' files by concern: `managing.go`, `shown.go`, `lock.go`, `served.go`; `Manager` owns the
      locks and the sign-ins, built with `Outside` and `SignInConfig`

## 12. Review 6

- [x] 12.1 A connector's ID, by which its secrets, its lock, its sign-in, its renewal and an approved call of it act
      (scenarios "A renewal renews only the connector it started for", "A call sends the keys of its connector only",
      "A sign-in of a connector kept again keeps nothing for it", "An approved call runs only for the connector it was
      approved for")
- [x] 12.2 A renewal flies in a context of its own, bounded by the connectors' timeout (D-13)
- [x] 12.3 The schema of a managing tool, the one source of its arguments' rules; a prepared call read only by
      `CallPrepared` (scenarios "Wrong arguments are named", "What a preparation adds is not taken from the model")
- [x] 12.4 `Left out:` and the line of a server that lists more tools than Duq reads (scenarios of "Duq reads a
      server's tools only up to its bounds")
- [x] 12.5 The bridge keeps its `Serve` error for `Close`; one rule of an input schema, in the port
- [x] 12.6 Error types named `…Error`; the words of an address flaw once, in `texts.go`; `Storable` held by the
      contract suite; the guidelines of tests and names; `answer` at the command's boundary
