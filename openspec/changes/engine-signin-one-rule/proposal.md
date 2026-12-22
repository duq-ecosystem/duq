## Why

The review of second mechanisms of 22.12 found the sign-in of an engine written more than once among the engine
adapters. Checked against the code, three rules exist twice:

- The attempt of a sign-in by a secret: ask the owner Duq's question, and, within the dialogue's check, check the
  answer and keep an accepted one in `Config.Credentials`. `claude.(*Engine).login` and `native.Login` each write
  it whole.
- The kept secret of a step: `Config.Credentials.Load`, where no kept secret is `engine.ErrSignedOut`.
  `claude.(*Engine).token` and the head of `native.(*Engine).step` each write it.
- The runtime's own sign-in: the command runs on the owner's terminal with the terminal's input, output and error
  output, and a failed command is "the <runtime> sign-in failed". `claude.RuntimeSignIn` and
  `antigravity.RuntimeSignIn` each write it.

A rule written twice is changed in one place and forgotten in the other. Nothing the owner observes changes here: no
requirement is added, changed or removed, and every text shown to the owner stays as it is.

## What Changes

- `internal/engine/adapter` gets the sign-in by a secret, `Secret` with its `Login`, and the kept secret of a step,
  `Config.KeptSecret`. It is the package of what an adapter declares of its sign-in, and it already holds
  `Credentials`, `Dialogue` and `RefusalError`, the parts of the rule.
- `internal/engine/process` gets `SignIn`, the run of a runtime's sign-in command on the owner's terminal. It is the
  package of what the adapters of a vendor's runtime share.
- `claude` keeps what is its own: the text of its question, the form of its token, the step of the CLI that checks a
  token and the error that names a refused one, and the need of a terminal. `native` keeps the text of its question,
  the request that checks a key and the text of a refused key. `antigravity` keeps its command.
- Deleted: `claude.(*Engine).token`, and the bodies the three functions replace.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No requirement changes.

## Impact

- Code: `internal/engine/adapter/adapter.go`, `internal/engine/process/process.go`,
  `internal/engine/claude/{claude,signin}.go`, `internal/engine/native/{native,signin}.go`,
  `internal/engine/antigravity/signin.go`.
- Nothing new is stored. No dependency, process, table or mechanism is added. The import rules of `.golangci.yaml`
  stay as they are.

## Deliberately absent

- The pair `New` and `newEngine` of `claude` and of `antigravity` stays. The review names it a duplicate caused by two
  seams of the bridge's listener, `Config.Listen` and `mcpbridge.Listen`. It is one line in each adapter that joins
  the two seams; the two become one only where the seams are declared, in `internal/engine/mcpbridge` and
  `internal/engine/process/processtest`, which this change does not touch.
- The recognition of a refused secret stays in each adapter: the Claude CLI names it with an error of its own, shown
  as it is, and the provider with the status 401, shown with the native adapter's text. They are two rules.
- `antigravity.Login` stays: it asks nothing and keeps nothing; it reads the runtime's status.
