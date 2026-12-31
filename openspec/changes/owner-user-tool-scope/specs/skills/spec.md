## MODIFIED Requirements

### Requirement: Static core skill tools and session tool contour
`internal/skills/tools` SHALL provide four tools (`skill_save` and `skill_delete` with `Consequences: true` and validating `Card` (`A-12`); `skill_list` and `skill_read` with `Consequences: false`) with 100% static `Description` and `InputSchema` (`Solve -> Verify -> Distill`). Owner-initiated turns across all sessions (including `ByOwner` messages and `kindTrigger` turns in group sessions) SHALL expose all four via `Gate`; non-owner turns SHALL expose none.

#### Scenario: Pipeline: Static core skill tools preserve descriptions and manage skills end to end
- **GIVEN** `skillstools.Tools` and `skillstools.ReadOnlyTools` over a `skills.Store`
- **WHEN** `skill_save`, `skill_list`, `skill_read` (both `SKILL.md` and a `references/` file), and `skill_delete` validate cards and execute
- **THEN** `skill_save` and `skill_delete` declare `Consequences == true` with `Card` callbacks that pre-validate and freeze canonical arguments (refusing invalid payloads before showing a card, and refusing non-existent skills in `skill_delete.Card` while propagating unexpected store errors), `skill_list` and `skill_read` declare `Consequences == false`, and every tool keeps byte-identical `Description` and `InputSchema` before and after mutations

#### Scenario: Pipeline: Group triggers access read-only skill tools while participant turns keep ChatTools quarantine
- **GIVEN** an agent wired with all four skill tools in `Gate` and `ChatTools` without skill tools
- **WHEN** turns run in `"main"`, `"topic:telegram:42/topic/7"`, an owner `ByOwner` message and a `kindTrigger` turn in `"group:telegram:-1001/topic/77"`, and a non-owner participant `kindMessage` turn in `"group:telegram:-1001/topic/77"`
- **THEN** `"main"`, `"topic:telegram:42/topic/7"`, the owner group turn, and the group `kindTrigger` turn see all four skill tools and owner tools, while the non-owner participant turn sees zero skill tools

#### Scenario: Owner saves a skill and binds a topic trigger that executes it in the topic session
- **GIVEN** the production installation with an allowlisted Telegram forum topic
- **WHEN** the owner approves saving a skill with a `references/` template via `skill_save` and binds a trigger or topic prompt reading the skill via `skill_read`
- **THEN** the turn runs inside the topic's persistent session, reads the skill via `skill_read`, and follow-up turns in that topic see the prior skill-driven turn in its session context
