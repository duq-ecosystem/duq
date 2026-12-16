## Why

A clean installation on production showed two faults of the installer's dialogue. After the first private message to
the bot the installer asked `Is this you? [y/n]:`: the person installing is the one who has just written to the bot,
so the question asks nothing. With the engine `native`, a valid API key pasted at `API key of the model provider:`
was answered `The provider refused this key.` twice: the input was hidden, so the owner could not see what arrived,
and the reader handed to the provider whatever the terminal sent. A terminal in bracketed paste mode wraps a paste in
`ESC[200~ … ESC[201~`, and the hidden reader kept the markers in the key; a paste shortcut the terminal does not paste
on (Ctrl+V) is the terminal's literal-next key, which swallowed the Enter after it and left an empty line, which went
to the provider and came back as a refusal.

## What Changes

- The first private sender to the bot becomes the owner. The installer prints `Owner: <name> (<id>)` and goes on; the
  question `Is this you? [y/n]:` and the wait for another sender after `n` are gone.
- The question `API key of the model provider:` shows what is typed or pasted, like every other question of the
  installer. On a terminal the line is read in bracketed paste mode: a paste arrives without its markers, and a control
  key that is not an edit adds nothing.
- An empty answer to the key question is asked again without asking the provider. `The provider refused this key.` is
  printed only for a key the provider refused.
- `README.md` describes the owner step without a confirmation.

## Capabilities

### Modified Capabilities
- `install`: the requirement of the owner is replaced by one in which the first sender is the owner, without a
  confirmation; the scenario `Declined owner waits for the next sender` goes with it.
- `engine-native`: a new requirement: the key question shows its input, reads a paste without its markers, and asks
  again after an empty answer.

## Impact

- `internal/install`: `owner`; the helper `confirm`, used only by the owner question, is removed.
- `internal/engine/native`: `Login` and its line reader. The line editor is `golang.org/x/term`'s `Terminal`, a
  maintained library the adapter already depends on; no new dependency.
- Nothing new is stored. No new mechanism: no timer, retry, limit or check.
- Deliberately absent: a way to choose another owner than the first sender during installation; the owner identifier
  in `.env` is the way to change it.
