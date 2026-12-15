# Tasks

Each task is done test-first: the failing test of every scenario it names, seen failing for the right reason, then
the minimum code. Scenario names refer to the spec deltas of this change.

## 1. Domains and interface

- [x] 1.1 `internal/agents` (D-2): the lead's instructions and the five built-in domains; `DUQ_NODE_DOMAINS_DIR`;
  "Domains directory is relative", "Domain without instructions stops the node", "Domain with an unknown field stops
  the node", "Domain with the name of a built-in one stops the node", "Domain with an unset secret variable stops the
  node"; documents of D-1 and D-9; "Stack starts from the example configuration" stays green.
- [x] 1.2 The engine interface of D-3.

## 2. Engine

- [x] 2.1 The doubles of D-7; "Engine passes the system text", "Engine calls a tool of a tool server", "Engine
  reports a tool error", "Engine cannot call a tool server the session does not have" (D-4, D-8).

## 3. Node

- [x] 3.1 The tool server (D-5): "Tool request without the secret is refused", "Unknown agent is refused", "The lead
  cannot be delegated to".
- [x] 3.2 The lead's turn (D-6): "Lead gets its instructions and the list of domains", "Built-in domains are loaded",
  "Domain from the directory becomes a specialist", "Delegated task is answered by the specialist", "Lead's
  conversation holds only its own messages", "Specialist does not see the conversation", "Specialist does not see an
  earlier delegation", "Specialist cannot delegate", "Specialist uses a tool of its domain", "Tool server gets the
  domain's secret", "Specialist cannot use a tool of another domain", "Lead cannot use a domain's tool", "Specialist's
  failed turn is reported"; "Tool permission is rejected" stays green.

- [x] 3.3 Domains with a runner (D-5a): "Domain with a runner answers a delegation", "Runner's error is reported",
  "Domain with a runner and instructions stops the node"; the lead's list scenario with `remote`.

- [x] 3.4 "Runner gets the domain's secret"; a result of `run` that is not one text block is the error of D-5a.

- [ ] 3.5 The runtime's read of a tool description and the system text of a loaded session (D-4, D-7): the double
  asks the `read_file` permission first — the tool scenarios of the conformance suite go red, then the adapter allows
  it; "Conversation from before a node restart can delegate"; the `tool refused` log line.

## 4. Production

- [ ] 4.1 `DUQ_NODE_DOMAINS_DIR` in the server's `.env`; push; the pipeline is green.
- [ ] 4.2 "Pipeline: production delegates a task".
