## Why

The specs of the connectors state what the owner observes and not how the code is built: no package, no port's
signature, no table's DDL, no variable's type, no library and no budget. An implementer is left to read the code
to learn its shape, and the code then defines the spec. Several requirements are also vague or wrong against the
code: a scenario that repeats another, a title that says the opposite of what it shows, texts the code no longer
says, a scenario that demands a test of what cannot be shown.

## What Changes

- Every capability of the group gains its structure as requirements: its packages with their imports and their
  importers, one requirement per port with the Go signatures and the errors by name, what is stored with the DDL
  and the names of the secrets, every variable with its type and what refuses it, the libraries, and a budget of
  lines per package.
- `external-connectors`: three requirements are replaced (by seven exact ones and by the requirement of what is
  stored), two are corrected in place, two are added for behaviour the code has and the spec did not state.
- `connector-hardening`: one requirement is corrected (the text of a response past the bound; a result cut at a
  whole character), one is added (a card that refuses).
- `connector-sign-in`: one requirement is replaced (its scenario demanded a test of what cannot be shown).
- `tool-discovery`: one requirement is corrected (what a record of the search holds), one is added (a call Duq
  cannot check).
- The structure stated is the target: what `connector-rules`, `argument-check`, `secret-names`, `agent-runner` and
  `linter-cover` leave, and, where none of them covers a defect, what `design.md` lists under "Gaps the code must
  close".

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: behaviour made exact; packages, ports, stored, configuration, libraries, budget.
- `connector-hardening`: behaviour made exact; where each rule is written, configuration, budget.
- `connector-sign-in`: one requirement replaced; packages, ports, stored, configuration, libraries, budget.
- `tool-discovery`: behaviour made exact; package, stored, configuration, libraries, budget.

## Impact

Specs first: the pull request that proposes this change writes no code and no test. Stored: no table, no column
and no secret is added or changed; the DDL of `connectors` and `connector_tools` and the names `connector/<name>`
and `oauth/<name>` are written down as they are. Dependencies: none added. The code that the gaps of `design.md`
ask for is written by the tasks of this change, after the changes in flight that own the same files are on
`master`.

Absent on purpose: no capability is dropped; no new mechanism (no timer, limit, retry, cache, table or variable);
no step of the pipeline and no program that counts lines — a budget is read in the description of a pull request,
which already states its lines before and after.
