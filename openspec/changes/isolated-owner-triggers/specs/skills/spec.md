## MODIFIED Requirements

### Requirement: Static core skill tools and session tool contour
`internal/skills/tools` SHALL provide four `Consequences: false` tools (`skill_save`, `skill_list`, `skill_read`, `skill_delete`) with 100% static `Description` and `InputSchema` (`Solve -> Verify -> Distill` in `skill_save` and `persona`). Owner sessions (`"main"`, `"topic:*"`, `"trigger:*"`, `"task:*"`) SHALL expose all four tools, group `kindTrigger` turns SHALL expose read-only `skill_list` and `skill_read` via `ExternalGate`, and participant `ChatTools` turns SHALL expose none.

#### Scenario: Pipeline: Static core skill tools preserve descriptions and manage skills end to end
- **GIVEN** `skillstools.Tools` and `skillstools.ReadOnlyTools` over a `skills.Store`
- **WHEN** `skill_save`, `skill_list`, `skill_read` (both `SKILL.md` and a `references/` file), and `skill_delete` execute
- **THEN** every tool declares `Consequences == false`, keeps byte-identical `Description` and `InputSchema` before and after mutations, returns structured JSON results, and surfaces validation or missing-skill errors cleanly as tool error results

#### Scenario: Pipeline: Group triggers access read-only skill tools while participant turns keep ChatTools quarantine
- **GIVEN** an agent wired with all four skill tools in `Gate`, `ReadOnlyTools` (`skill_list`, `skill_read`) in `ExternalGate`, and `ChatTools` without skill tools
- **WHEN** turns run in `"main"`, `"topic:telegram:42/topic/7"`, a `kindTrigger` turn in `"group:telegram:-1001/topic/77"`, and a participant `kindMessage` turn in `"group:telegram:-1001/topic/77"`
- **THEN** `"main"` and `"topic:telegram:42/topic/7"` see all four skill tools, the group `kindTrigger` turn sees `skill_list` and `skill_read` without `skill_save`, `skill_delete`, `bash`, or `journal`, and the group `kindMessage` turn sees zero skill tools

#### Scenario: Owner saves a skill and binds a topic trigger that executes it in the topic session
- **GIVEN** the production installation with an allowlisted Telegram forum topic
- **WHEN** the owner saves a skill with a `references/` template via `skill_save` and binds a trigger targeting that topic whose prompt reads the skill via `skill_read`
- **THEN** the trigger fires inside the topic's persistent session, reads the skill and reference via `skill_read`, and a follow-up question in that topic sees the prior skill-driven turn in its session context
