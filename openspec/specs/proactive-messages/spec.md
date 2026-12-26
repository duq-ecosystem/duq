# proactive-messages Specification

## Purpose

Autonomous proactive turns (`version`, `notice`, `signal`, `trigger`) run through one declarative `kinds` table, stream thoughts and drafts into the default channel via `live.go` while holding back `NO_REPLY`, use a core startup signal (`[startup: version <v>]`), and keep owner conversation turns safe from silent background checks (`keepTurns`).

## Requirements

### Requirement: Declarative input kind table and uniform default-channel draft streaming
`internal/agent` SHALL define every input kind in one declarative `kinds` table (`kindSpec`) governing `ownerSpoke`, `closesApprovals`, `preparesApproval`, `coreCommand`, `autonomous`, and `carriesOwnerLang`. Autonomous turns (`version`, `notice`, `signal`, `trigger`) SHALL stream thinking and draft text into the default channel (`place.channel`) through the shared `drafter` (`live.go`) while `chosen-silence` (`visible`) holds back `NO_REPLY` and closes silent turns with `answer.withheld`.

#### Scenario: Pipeline: Autonomous turns stream thoughts to default channel and withhold NO_REPLY
- **GIVEN** a started agent whose default channel implements `channel.Drafts`
- **WHEN** an autonomous `trigger` turn runs and streams thinking before replying `NO_REPLY`, and a second `trigger` turn streams thinking and replies `Heads up`
- **THEN** the default channel receives `Draft` updates for both turns, sends nothing for the `NO_REPLY` turn (`answer.withheld`), and delivers `Heads up` once for the second turn

### Requirement: Startup version signal and trigger protocol in compiled persona
`internal/agent/version.md` SHALL emit `[startup: version %s]` followed by the release notes without inline owner-voice instructions, and `internal/persona/agent.md` SHALL define both `[startup: version <v>]` and `[trigger "<name>" (id: <id>)]` under `# Protocol` within `persona.MaxAgentBytes` (`3600` bytes).

#### Scenario: Pipeline: Startup version signal emits bracketed startup header and persona stays bounded
- **GIVEN** an agent starting on version `1.2.3.4` with release notes and compiled `persona.Compiled`
- **WHEN** the startup version turn runs
- **THEN** the model receives `[startup: version 1.2.3.4]` at the top of the version input, `Compiled.Agent` names `[startup: version <v>]` and `[trigger "<name>" (id: <id>)]`, and `len(Compiled.Agent) <= 3600`

### Requirement: Silent autonomous turns do not evict kept conversation turns
Autonomous turns (`kinds[k].autonomous`) closed with `answer.withheld` and zero requested approvals SHALL NOT displace non-silent turns from the `DUQ_CONTEXT_KEEP_TURNS` tail during compaction (`trimKeptTurns`), while preserving monotonic `seq` cutoffs and falling back cleanly when silent turns themselves exceed one engine request.

#### Scenario: Pipeline: Silent autonomous turns preserve kept owner turns during compaction
- **GIVEN** an agent with `KeepTurns: 2`, two answered owner turns, and three silent autonomous `trigger` turns closed with `answer.withheld`
- **WHEN** a new message triggers compaction before the kept owner turns fit
- **THEN** `summarising` preserves both owner turns in `KeepTurns` without being evicted by the silent autonomous turns, and falls back cleanly when silent turns themselves overflow the request
