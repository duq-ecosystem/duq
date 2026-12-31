## Why

Audit of the `skills` capability turned up three concrete edge cases:
1. `internal/skills` normalized `\r\n` but not bare `\r` line endings, did not run UTF-8 / NUL / control-character checks on decoded quoted frontmatter scalars or normalized descriptions, only rejected a fixed subset of YAML block scalar headers (missing e.g. `|2`), allowed control characters in reference paths, and matched `scripts/` case-sensitively.
2. `internal/skills/tools` validated only slug syntax in `skill_delete.Card`, allowing approval cards to be shown for skills that do not exist in the store.
3. `web/src/SkillsScreens.tsx` swallowed `GetSkill` load failures (and missing `res.skill` payloads) in edit mode, rendering an empty editable form that could overwrite or delete a skill; it also keyed reference rows by array index and kept the `"Saved"` notice visible after subsequent edits.

## What Changes

- In `internal/skills`:
  - Normalize both `\r\n` and bare `\r` line endings to `\n` in `Prepare`.
  - Add `hasControlChar` and reject control characters (`< 0x20` or `0x7f`) in normalized descriptions and reference paths.
  - Reject any YAML block scalar starting with `|` or `>` and validate unquoted double-quoted frontmatter scalars with `checkText`.
  - Reject `scripts` path segments case-insensitively (`strings.EqualFold`) in `canonicalReferencePath`.
- In `internal/skills/tools`:
  - Pass `skills.Store` into `cardDelete` so `skill_delete.Card` checks `store.Get(ctx, name)`, returning a refusal string on `ErrNotFound`/`ErrInvalid` and propagating unexpected store errors before creating an approval card.
- In `web/src`:
  - Give skill reference rows stable numeric IDs (`useRef`) instead of array-index keys.
  - Track `loadError` and `reloadSeq` in `SkillEditorScreen`, treat missing `res.skill` as an error, and render a retryable error state (hiding Save/Delete controls) when loading an existing skill fails.
  - Clear the `"Saved"` notice whenever any editor field or reference row changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `skills`: Enforce bare `\r` normalization, UTF-8/NUL/control-character checks on frontmatter and descriptions/paths, full `|`/`>` block scalar rejection, case-insensitive `scripts/` rejection, and `skill_delete.Card` existence checks before showing an approval card.
- `mini-app`: Render a retryable error state instead of an empty editable form when `GetSkill` fails in edit mode, preserve reference rows with stable keys, and clear stale `"Saved"` notices on edit.

## Impact

- `internal/skills`
- `internal/skills/tools`
- `web/src`
