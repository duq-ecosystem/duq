## MODIFIED Requirements

### Requirement: The owner views creates edits and deletes skills in the Mini App
`HomeScreen` SHALL link to `#/skills`, and `SkillsScreens` (`#/skills`, `#/skills/new`, `#/skills/<name>`) SHALL list skills, edit `SKILL.md` and `references/` via `SaveSkill`, and delete via `DeleteSkill` after confirmation (`A-26`). On `GetSkill` load failure in edit mode, it SHALL show a retryable error without Save/Delete controls, use stable reference keys, and clear `"Saved"` on edits.

#### Scenario: Pipeline: Mini App renders SkillsScreen creates edits and deletes skills
- **GIVEN** `ClientService` serving `ListSkills`, `GetSkill`, `SaveSkill`, and `DeleteSkill`
- **WHEN** the owner opens `#/skills`, creates a new skill, opens `#/skills/<name>` to edit its `SKILL.md` and `references/` (including when `GetSkill` initially fails and is retried), and deletes it after confirmation
- **THEN** the Mini App renders the skill list, shows a retryable error state without Save/Delete controls until `GetSkill` succeeds, preserves remaining reference rows cleanly when removing an earlier row, clears the `"Saved"` notice on edit, calls `SaveSkill` on create and edit, and calls `DeleteSkill` only after confirmation
