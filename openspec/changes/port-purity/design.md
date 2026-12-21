## Decisions

- **D-1** `internal/engine/adapter` takes, unchanged, `Adapter`, `Config`, `Setup`, `Dialogue`, `Terminal`,
  `Credentials` and `RefusalError` from `internal/engine`. It imports `internal/engine` for `Engine`. Its importers:
  the engine adapters, `internal/engine/registry`, `internal/engine/process` where it names `Config`,
  `internal/credentials/file`, `internal/credentials/store`, `internal/install`, `cmd/duq`.
- **D-2** `internal/channel/adapter` takes, unchanged, `Adapter`, `Install`, `Credential` and `Texts` from
  `internal/channel`. Its importers: `internal/channel/telegram`, `internal/channel/registry`, `internal/install`,
  `cmd/duq`.
- **D-3** `internal/agent` builds the summary block where it builds a request (one function beside the context
  assembly, called at both places that set `Request.Summary`); an empty summary stays empty.
  `internal/engine/native` and `internal/engine/transcript` use `req.Summary` as given. `engine.Summary` is deleted.
  The journal keeps the summary's text as now.
- **D-4** `.golangci.yaml`: one depguard deny list of `net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`
  added to the rules `dialog`, `ports`, `engine`, `agent`, `approval`, `discovery`, `connectors`,
  `connectors-manager`; the two new packages get rules of their own that allow the standard library and their port;
  `internal/agent`'s rule denies both; a rule denies the engine adapters outside `internal/engine/registry`, as the
  channel side has.
- **D-5** `A-2`, `A-3` of `docs/architecture.md` and the rows of `AGENTS.md` state the two packages and the rule.

No type, field or function changes but its package. No mechanism is added.
