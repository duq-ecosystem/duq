## Why

`internal/version/notes/0.0.0.0.md`, written by `version-greeting`, says
`You sign my engine in right here in the chat, and I delete your secret answers at once.` That is not what Duq does:
the sign-in of the engine runs on the installer's terminal (`signin-terminal`), for `claude` and `antigravity` on their
CLIs' own screens (`signin-native-screens`). The notes are the text the model retells in the greeting of `0.0.0.0` and
the body of the GitHub release `0.0.0.0`, not yet released, so the false line would reach the owner twice.

## What Changes

- The line of the sign-in in the chat is removed from `internal/version/notes/0.0.0.0.md`; the other five lines stay.
- The quote of the notes in `openspec/changes/version-greeting/design.md` is brought to the file, so that no document
  of the repository states the line.
- A test of `internal/version` fails when a line of the notes of the current version says the engine is signed in in
  the chat.

## What is stored

Nothing.

## What is deliberately absent

- No new line in place of the removed one: the sign-in on the terminal is part of the installation, not something the
  owner does in the chat.
- No change of `internal/version/VERSION`: it stays `0.0.0.0`.

## Capabilities

### Modified Capabilities

- `version-greeting`: the notes of `0.0.0.0` state nothing Duq does not do.

## Order of archiving

The requirement is added to `version-greeting`, unarchived; this change is archived after it.

## Impact

- `internal/version/notes/0.0.0.0.md`, `internal/version/version_test.go`.
- `openspec/changes/version-greeting/design.md`: the quote of the notes.
- `docs/capabilities.md`: the row of `notes-without-chat-signin`.
