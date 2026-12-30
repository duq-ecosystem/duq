# Design: skills

## Architecture & Invariants

1. **Declarative Agent Skills in Postgres (`A-6`, `A-17`, `A-19`)**:
   - `0025_skills.sql` creates `skills` empty out of the box — no hardcoded owner workflows, chat bindings, or schedules live on a skill.
   - `skills.Prepare` validates lowercase kebab-case `name` (`^[a-z0-9]+(-[a-z0-9]+)*$`, `<= 64` bytes), single-line `description` (`<= 1024` bytes), `SKILL.md` `content` (`<= 64 KiB`), synchronizing or synthesizing canonical YAML frontmatter (`name` and `description`), and canonicalizing relative `references/<path>` text entries (`<= 32` files, `<= 64 KiB` each, `<= 256 KiB` total) while rejecting `..`, leading `/`, `\`, NUL bytes, and any `scripts/` or non-`references/` subdirectories (`ErrInvalid`).
   - `skills.Store` exposes 4 methods (`Save`, `Get`, `List`, `Delete` — `<= 5` per `A-4`) and reaches nothing of the machine (`A-3`).

2. **100% Static Core Tools & Session Access Contour (`A-11`, `prompt-cache`)**:
   - `internal/skills/tools` builds four `Consequences: false` tools (`skill_save`, `skill_list`, `skill_read`, `skill_delete`) whose `Description` and `InputSchema` never change at runtime, preventing prompt-cache invalidation and `antigravity` ACP / `claude` CLI restarts.
   - Discovery uses `skill_list` (returning `name`, `description`, `references`, timestamps as a normal `tool_result`), and progressive disclosure uses `skill_read(name, file?)` (returning `SKILL.md` + reference file list when `file` is omitted, or a single `references/<path>` file when `file` is provided).
   - Wiring in `cmd/duq/core.go`:
     - Owner sessions (`"main"` and `"topic:<channel>:<address>"`) receive all four tools via `Gate` (`allTools`).
     - Group `kindTrigger` turns (`"group:<channel>:<address>"`) receive `ReadOnlyTools` (`skill_list`, `skill_read`) via `ExternalGate` (`externalTools`) alongside external MCP connectors and `ChatTools`, with zero `skill_save`/`skill_delete` and zero host/journal/admin tools.
     - Group and stranger-DM participant messages (`kindMessage`) remain strictly on `ChatTools` (zero skill tools).

3. **`ClientService` & Mini App (`A-26`)**:
   - `proto/duq/client/v1/client.proto` adds `ListSkills`, `GetSkill`, `SaveSkill`, and `DeleteSkill` paired 1-to-1 with `client.SkillActions` (`List`, `Get`, `Save`, `Delete`) in `TestPipelineActionsAndMethodsArePaired`.
   - `internal/client` holds zero business logic and imports neither `internal/skills` nor any Postgres store (`A-26`); `cmd/duq/client_skills.go` adapts `skills.Store` + `skills.Prepare`.
   - `web/src/SkillsScreens.tsx` adds `#/skills`, `#/skills/new`, and `#/skills/<name>` reachable from `HomeScreen` to inspect, create, edit (`SKILL.md` and `references/`), and delete skills with confirmation.
