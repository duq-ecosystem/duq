## Why

The spec `owner-identity` still describes the pairing link as the archived change `link-open-copy` left it: plain text
with no terminal hyperlink, two hint lines under it, and a QR code that needs the rows of the code plus 6. The later
archived changes `link-buttons` and `link-without-buttons` changed the screen, and the code follows them: the link is
one OSC 8 hyperlink with `id=duq-link`, one dim hint line `Ctrl+click opens the link · right-click copies it` is under
it, no button is shown, and the QR code needs the rows of the code plus 5 (`linkRows` in
`internal/install/screen/styled.go`). A mismatch between `openspec/specs/` and the code is a defect; this change brings
the spec in line with the code and with the owner's decision verified on the production installation: the pairing
screen is the prompt, the link as a hyperlink, that one hint line and the QR code, with no `[ Open ]` and no
`[ Copy link ]` button, and the link does not open by itself.

## What Changes

- `owner-identity`, `The pairing on a terminal is styled`: the link is the one hyperlink of `link-buttons` with its one
  hint line and no button, and opens only by the owner's click. Its scenarios name one hint line; the scenario of the
  plain-text link becomes the scenario of the hyperlink; without colours the hyperlink and the hint stay; a dumb
  terminal shows the prompt and the link alone, without the hint.
- `owner-identity`, `The QR code is drawn only where it fits`: the rows of the code plus 5 (the prompt, the link, the
  hint line, the empty line and the wait's line); the screen without a QR code shows the prompt, the link and the hint.

## What is stored

Nothing.

## What is deliberately absent

- No code, test, configuration or pipeline file changes: the code and its tests already do what the corrected spec
  states, and no test pins the old wording.
- No change of the hint's wording, the hyperlink, its `id`, the QR code or its colours.
- `docs/capabilities.md` is not changed: its rows tell what each capability brought when it was done.
- The version is not raised.

## Capabilities

### Modified Capabilities

- `owner-identity`: the two requirements of the styled pairing that still describe the screen of `link-open-copy`.

## Impact

- `openspec/specs/owner-identity/spec.md` once archived. No dependency, process, table or mechanism is added.
