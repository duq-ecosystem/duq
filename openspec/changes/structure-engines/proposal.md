## Why

The owner found every capability spec wrong on 21.12.2026: a spec states what the owner observes and leaves unsaid
how the code is built, so an implementer still has to decide the packages, the ports, what is stored, the variables,
the libraries and the size. The specs of the engines are rewritten to the form that leaves no such question.

## What Changes

- Every spec of the group gains, as requirements with scenarios: its packages (path, one duty, what each may import,
  who alone may import it), one requirement per port with the Go signatures and the errors by name, what it stores
  (the DDL verbatim, the names of secrets and files), every configuration variable with its type and what refuses it,
  the libraries by module path with what stays written by hand, and the budget of lines per package.
- The structure stated is the target the changes in flight leave (`port-purity`, `native-sdk`, `engine-runtimes`,
  `node-tunnel`, `install-app`, `agent-runner`, `secret-names`, `linter-cover`), not the present layout.
- Seven requirements are removed. Three state a past deployment or an absence a past change left
  (`Production keeps its engine`, `Production keeps its engine after the Claude engine`, `The setup dialogue in the
  channel is gone`). Four are replaced under a new name because they were wrong or demanded a test that shows nothing:
  the two of `engine-isolation` whose pipeline scenarios read the text of `deploy/compose.yaml` (one of them names a
  bus the stack does not have), the Antigravity environment whose production scenario showed only an answer, and the
  time limits of a sign-in, stated as a rule about two files' text.
- The Antigravity adapter, which no spec described beyond its environment and its sign-in, gets its behaviour as the
  code has it on production: the kept `agy acp` process, the permission for Duq's tools only, its failures by name.
- No code and no test changes in this change. No behaviour the owner observes is dropped.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-native`: the port of a model call, the adapter's declaration, the registry, the native adapter and the key
  in the store of secrets are stated as packages, ports, stored, configuration, libraries and budget.
- `engine-claude`: the Claude adapter, the shared runtime frame, the MCP bridge and the transcript are stated so.
- `engine-isolation`: the remote engine, the file of a runtime's sign-in and the Antigravity adapter are stated so;
  three requirements are replaced; the Antigravity adapter's behaviour is added.
- `engine-command`: the command port and the engine command are stated so.
- `signin-native-screens`: the sign-in files of the two runtime adapters are stated so; one requirement is replaced.
- `signin-outcome`: the check of a dialogue is stated so.
- `signin-retry`: the refusal and the loop of attempts are stated so.
- `signin-terminal`: the dialogue port and `duq login` are stated so; one requirement is removed.

## What is stored

Nothing new. The specs state what exists: the row `engine/native` of the table `secrets` (the provider's key), the
file `credential`, mode 0600, of the engine's directory on the volume `engine-data` (a runtime's sign-in), the file
`claude/mcp.json` there, and the Antigravity CLI's own sign-in under its `HOME`. No table belongs to the engines.

## What is deliberately absent

No step of the pipeline, no check program, no acceptance step and no key is added: the budget is held by the two
numbers a pull request already states and by the lead's reading of it, the import rules by the linter that already
runs. No mechanism (timer, limit, retry, cache, queue, table, flag, filter) is added to any spec.

## Impact

`openspec/specs/` of the eight capabilities, at the archive of this change. The code follows by the changes in
flight and by the tasks of this change, each its own pull request.
