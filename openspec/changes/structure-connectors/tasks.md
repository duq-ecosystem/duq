## 1. The gaps

Each task closes the gap of the same number in `design.md`, after the change in flight it names is on `master`,
with a test first where behaviour is new.

- [ ] 1.1 Gap 1: `ToolStore.ReplaceTools` takes `replace`; the rule of an unchanged tool is written in the manager
  once; the contract suite and both stores follow
- [ ] 1.2 Gap 2: the managing tools and `tool_call` check arguments by `toolschema.Check`; `decode` and its types
  are deleted (after `argument-check`)
- [ ] 1.3 Gap 3: the names of the secrets come from `internal/secrets` (after `secret-names`)
- [ ] 1.4 Gap 4: `SignIns` is built with the context of the core's run and alone holds a sign-in under way; the
  flag `again` becomes the function a sign-in ends with; `Refuse` returns the reason and whether the `state` was known (after `agent-runner`)
- [ ] 1.5 Gap 5: `Connector.Connected` has no JSON name; the test of a frozen argument that names it
- [x] 1.6 Gap 6: `DUQ_CONNECTORS_SEARCH_LIMIT` above 100 stops the core; the test of
  `A wrong variable of the catalogue stops the core`
- [x] 1.7 Gap 7: `text` of the client of the servers reads a content's type by a type switch
- [ ] 1.8 Gap 8: the client of the registry asks through `http.Client` with its `Timeout`
- [ ] 1.9 Gap 9: the strict lists of `.golangci.yaml` allow exactly what the deltas state (after `linter-cover`)

## 2. Production and the archive

- [ ] 2.1 Deploy, and verify on the production installation every scenario of the four deltas whose title does
  not start with `Pipeline:`
- [ ] 2.2 Archive the change: `openspec-archive-change`, after `connector-rules` and `argument-check` are archived
