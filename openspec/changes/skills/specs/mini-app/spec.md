## ADDED Requirements

### Requirement: The owner views creates edits and deletes skills in the Mini App
`HomeScreen` SHALL surface a `Skills` entry navigating to `#/skills`, and `SkillsScreens` (`#/skills`, `#/skills/new`, `#/skills/<name>`) SHALL list skills, view and edit `SKILL.md` content and `references/` files via `SaveSkill`, and delete skills via `DeleteSkill` after confirmation (`A-26`).

#### Scenario: Pipeline: Mini App renders SkillsScreen creates edits and deletes skills
- **GIVEN** `ClientService` serving `ListSkills`, `GetSkill`, `SaveSkill`, and `DeleteSkill`
- **WHEN** the owner opens `#/skills`, creates a new skill, opens `#/skills/<name>` to edit its `SKILL.md` and `references/`, and deletes it after confirmation
- **THEN** the Mini App renders the skill list, calls `SaveSkill` on create and edit, and calls `DeleteSkill` only after confirmation
