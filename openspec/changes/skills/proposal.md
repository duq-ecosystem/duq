# Proposal: skills

## Summary

Add universal, out-of-the-box empty declarative `skills` in the Agent Skills format (`SKILL.md` with YAML frontmatter `name` and `description` plus text `references/`, forbidding executable `scripts/`) backed by Postgres (`A-6`), exposed to all engines (`A-11`) through four 100% static `Consequences: false` core tools (`skill_save`, `skill_list`, `skill_read`, `skill_delete`) integrated with the `DUQ-65` session/trigger contour and managed through `ClientService` and the Telegram Mini App (`A-26`).

## Motivation

`persona` is boot-sealed (`<= 3600` bytes) and `context-compaction` inevitably summarizes away multi-step standard operating procedures (SOPs) and output templates over long conversations. At the same time, triggers (`triggers`) answer *when* and *where* (`(channel, address)`) to run a task, not *how* a reusable multi-step procedure works across chat, voice, and scheduled topic runs. Storing pure declarative `SKILL.md` recipes in Postgres and reading them via static tools preserves prompt-cache byte stability (`claude`, `antigravity`, `native`) while letting topic-bound triggers read shared procedures (`skill_list`, `skill_read`) directly inside the target topic's persistent session.

## Scope

- Postgres migration `0025_skills.sql` creating an empty `skills` table (`name`, `description`, `content`, `references_json`, `created_at`, `updated_at`).
- Domain port `internal/skills` (4-method `Store` per `A-4`, Agent Skills `name`/frontmatter/`references/` validation, forbidding `scripts/`), in-memory `internal/skills/skillstest` (`Memory` + `Contract`), and `internal/skills/postgres`.
- Core tools package `internal/skills/tools` (`Tools` returning `skill_save`, `skill_list`, `skill_read`, `skill_delete` for owner sessions `"main"` and `"topic:*"`, and `ReadOnlyTools` returning `skill_list`, `skill_read` wired into `ExternalGate` for group `kindTrigger` runs; zero skill tools in participant `ChatTools`), with 100% static `Description` and `InputSchema` and `Solve -> Verify -> Distill` guidance in `skill_save` and `internal/persona/agent.md`.
- `ClientService` RPCs (`ListSkills`, `GetSkill`, `SaveSkill`, `DeleteSkill`) delegating to `client.SkillActions` (`A-26`) and Mini App `SkillsScreens.tsx` (`#/skills`, `#/skills/new`, `#/skills/<name>`).
