# skills Specification

## Purpose

Declarative procedural skills in the Agent Skills format (`SKILL.md` YAML frontmatter + Markdown body + text `references/`, without executable `scripts/`) persisted in Postgres (`A-6`) and exposed via static core tools (`skill_save`, `skill_list`, `skill_read`, `skill_delete`) across owner sessions, topic-bound group triggers, `ClientService`, and the Mini App (`A-26`).

## Requirements

### Requirement: Agent Skills format validation and Postgres storage
`internal/skills` SHALL validate Agent Skills (`SKILL.md` + text `references/`): normalize `\r\n`/`\r`, enforce kebab-case `name` (`<= 64`B), control-char-free single-line `description` (`<= 1024`B) synced with frontmatter, body (`<= 64 KiB`), and `references/<path>` (`<= 32`, `<= 256 KiB`), rejecting invalid UTF-8/NUL, block scalars, `..`, leading `/`, `\`, and `scripts/` (any case) with `ErrInvalid`.

#### Scenario: Pipeline: Agent Skills validation enforces name frontmatter references and forbids scripts
- **GIVEN** raw `Skill` inputs with valid/missing/mismatched/bare-`\r` YAML frontmatter, invalid UTF-8/NUL/control-character quoted or unquoted values, block scalars, shorthand and nested `references/` files, control characters in reference paths, path traversal `..`, and mixed-case `scripts/` paths
- **WHEN** `skills.Prepare` and `skills.ResolveReference` run
- **THEN** valid inputs (including bare `\r` line endings) normalize canonical YAML frontmatter and `references/<path>` keys while invalid slugs, mismatched frontmatter names, block scalars, invalid UTF-8, NUL/control characters, oversized payloads, traversal paths, and case-insensitive `scripts/` entries fail with `ErrInvalid`

#### Scenario: Pipeline: The store of skills keeps its contract in memory and on Postgres
- **GIVEN** `skillstest.Memory` in unit tests and `skills/postgres.Store` in integration tests
- **WHEN** `skillstest.Contract` runs against the store
- **THEN** `Save` (create and upsert preserving `CreatedAt`), `Get`, `List` (sorted by `name`), and `Delete` satisfy all persistence, validation, and `ErrNotFound` invariants

### Requirement: Static core skill tools and session tool contour
`internal/skills/tools` SHALL provide four tools (`skill_save` and `skill_delete` with `Consequences: true` and validating `Card` (`A-12`); `skill_list` and `skill_read` with `Consequences: false`) with 100% static `Description` and `InputSchema` (`Solve -> Verify -> Distill`). Owner sessions (`"main"`, `"topic:*"`, `"trigger:*"`, `"task:*"`) SHALL expose all four, group `kindTrigger` turns SHALL expose `skill_list` and `skill_read` via `ExternalGate`, and `ChatTools` turns none.

#### Scenario: Pipeline: Static core skill tools preserve descriptions and manage skills end to end
- **GIVEN** `skillstools.Tools` and `skillstools.ReadOnlyTools` over a `skills.Store`
- **WHEN** `skill_save`, `skill_list`, `skill_read` (both `SKILL.md` and a `references/` file), and `skill_delete` validate cards and execute
- **THEN** `skill_save` and `skill_delete` declare `Consequences == true` with `Card` callbacks that pre-validate and freeze canonical arguments (refusing invalid payloads before showing a card, and refusing non-existent skills in `skill_delete.Card` while propagating unexpected store errors), `skill_list` and `skill_read` declare `Consequences == false`, and every tool keeps byte-identical `Description` and `InputSchema` before and after mutations

#### Scenario: Pipeline: Group triggers access read-only skill tools while participant turns keep ChatTools quarantine
- **GIVEN** an agent wired with all four skill tools in `Gate`, `ReadOnlyTools` (`skill_list`, `skill_read`) in `ExternalGate`, and `ChatTools` without skill tools
- **WHEN** turns run in `"main"`, `"topic:telegram:42/topic/7"`, a `kindTrigger` turn in `"group:telegram:-1001/topic/77"`, and a participant `kindMessage` turn in `"group:telegram:-1001/topic/77"`
- **THEN** `"main"` and `"topic:telegram:42/topic/7"` see all four skill tools, the group `kindTrigger` turn sees `skill_list` and `skill_read` without `skill_save`, `skill_delete`, `bash`, or `journal`, and the group `kindMessage` turn sees zero skill tools

#### Scenario: Owner saves a skill and binds a topic trigger that executes it in the topic session
- **GIVEN** the production installation with an allowlisted Telegram forum topic
- **WHEN** the owner approves saving a skill with a `references/` template via `skill_save` and binds a trigger targeting that topic whose prompt reads the skill via `skill_read`
- **THEN** the trigger fires inside the topic's persistent session, reads the skill and reference via `skill_read`, and a follow-up question in that topic sees the prior skill-driven turn in its session context

### Requirement: What skills stores
The capability SHALL persist skills in the Postgres table `skills` (`internal/migrations/0025_skills.sql`), shipped completely empty out of the box, with columns `name` (`PRIMARY KEY`), `description`, `content`, `references_json` (`jsonb`), `created_at`, and `updated_at`. No secret and no `.env.example` variable is added.

#### Scenario: Pipeline: Migration 0025 creates an empty skills table
- **GIVEN** a freshly migrated Postgres database
- **WHEN** `skills/postgres.Store.List` runs immediately after `migrations.Up`
- **THEN** it returns zero pre-populated skills

### Requirement: skills is built of these packages
`internal/skills` (4-method `Store` and Agent Skills validation) SHALL import only the standard library and reach nothing of the machine (`A-3`, `A-4`). `internal/skills/tools` SHALL import only stdlib, `internal/skills`, `internal/tools`, `internal/toolschema`, and `jsonschema` (`deny: *machine`, imported only by `cmd/duq`). `internal/skills/postgres` SHALL be imported only by `cmd/duq`, and `internal/skills/skillstest` only by tests.

#### Scenario: Pipeline: The linter enforces skills package and machine boundaries
- **WHEN** `golangci-lint run` checks `internal/skills`, `internal/skills/tools`, `internal/skills/postgres`, and `internal/skills/skillstest`
- **THEN** `depguard` and `interfacebloat` enforce stdlib-only port boundaries, `<= 5`-method interfaces, `cmd/duq`-only adapter/tools imports, and test-only `skillstest` imports
