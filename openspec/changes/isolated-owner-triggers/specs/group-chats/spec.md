## MODIFIED Requirements

### Requirement: Independent multi-session threads in the journal fold
`internal/agent` SHALL partition conversation `context`, `summary`, runtime engine `session`, `silent` turn tracking, and pending `approvals` by `inputData.Session` (defaulting empty values to `"main"`). Turns in `"main"`, `"topic:<channel>:<address>"`, `"trigger:<id>"`, `"dm:<channel>:<sender>"`, `"group:<channel>:<address>"`, and `"task:<id>"` SHALL fold, compact, join, and resolve approvals independently without leaking into `"main"` or live voice `TalkerMessages`.

#### Scenario: Pipeline: Group and DM sessions stay isolated from main across turns and compaction
- **GIVEN** an agent with turns in `"main"`, `"topic:telegram:42/topic/7"`, `"group:telegram:-1001"`, and `"dm:telegram:77"`, including compaction in the group thread and a pending approval in `"main"`
- **WHEN** a group message arrives while `"main"` has an open approval, and the next `"main"`, `"topic:telegram:42/topic/7"`, and `"group:telegram:-1001"` turns build their `engine.Request` and `Snapshot`
- **THEN** the group message does not cancel `"main"`'s pending approval, each session sees only its own messages, summary, and runtime session, `"topic:telegram:42/topic/7"` retains owner tools and native drafts, and `Snapshot().TalkerMessages` holds `"main"` turns alone
