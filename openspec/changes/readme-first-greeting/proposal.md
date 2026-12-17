## Why

The first message Duq sent, on version 0.0.0.0, is kept in the repository as a keepsake and shown to a visitor of the
repository page.

## What Changes

- `docs/images/first-greeting-0.0.0.0.png` is added: the bubble of that message in Telegram, with no other part of
  the chat.
- `README.md` shows the picture under its introduction, with a one-line caption; the alt text carries the message's
  words.
- `AGENTS.md` maps the file.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. The greeting of a version and every other behaviour of Duq do not change.

## Impact

- Documents: `README.md`, `AGENTS.md`, `docs/images/first-greeting-0.0.0.0.png`.
- No code, test, configuration or pipeline file changes. Nothing new is stored. No dependency, process, table or
  mechanism is added. The version is not raised.

## Deliberately not changed

- The picture is not regenerated when the greeting changes: it shows the message of version 0.0.0.0 as it was sent.
