# Proposal: skills-approval-gate

## Why

Mutating procedural skills (`skill_save` and `skill_delete`) should only take effect with the owner's explicit consent, rather than allowing the model to silently create, overwrite, or delete saved skills on its own after multi-step turns. Routing `skill_save` and `skill_delete` through `approval.Gate` (`Consequences: true` with pre-validating `Card`, `A-12`) while keeping `skill_list` and `skill_read` read-only (`Consequences: false`) enforces deterministic owner confirmation in chat and rejects malformed skill payloads before any approval card is shown.

## What Changes

- Set `Consequences: true` and validating `Card` callbacks on `skill_save` and `skill_delete` in `internal/skills/tools/tools.go` (`cardSave` pre-validates via `skills.Prepare` and formats the skill name, description, and reference count; `cardDelete` pre-validates the skill slug and formats the deletion card), keeping `skill_list` and `skill_read` at `Consequences: false` and preserving 100% static `Description` and `InputSchema`.
- Update `saveDescription`, `delDescription`, and `internal/persona/agent.md` (`<= 3600` bytes) so Duq offers reusable workflows and calls `skill_save` / `skill_delete` on owner request with an owner approval card.
- Update unit and gate integration tests in `internal/skills/tools/tools_test.go`, `internal/persona/persona_test.go`, and `cmd/duq/client_skills_test.go`.
