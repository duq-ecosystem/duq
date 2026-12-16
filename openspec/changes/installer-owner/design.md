## Context

The installer's questions are read as plain lines from the terminal in canonical mode, so the terminal shows what is
typed. The key question of the engine `native` was the only one read with `term.ReadPassword`: canonical mode with
echo off. In canonical mode the terminal driver edits the line, and its literal-next key Ctrl+V quotes the next key, so
Ctrl+V and Enter leave no end of line and a second Enter ends an empty one. Bracketed paste markers, sent by a terminal
whose bracketed paste mode is on, are ordinary input to it. Both were reproduced on a pseudo-terminal: the old reader
returned `ESC[200~sk-pasted ESC[201~` for a bracketed paste and an empty key for Ctrl+V, Enter, Enter.

## Decisions

- `owner` waits for the first sender with `telegram.FirstSender`, prints `Owner: <name> (<id>)` and returns the
  sender's identifier. The confirmation loop and `confirm` are removed.
- The key reader of `native` on a terminal is one `golang.org/x/term` `Terminal` over the terminal file, kept for the
  whole sign-in so that input it has read past a line starts the next one. For each line it puts the terminal into raw
  mode, turns bracketed paste mode on, reads the line with its prompt, turns bracketed paste mode off and restores the
  terminal. `Terminal` echoes what is typed or pasted, drops the paste markers, ignores a control key it does not edit
  with, and returns `ErrPasteIndicator` with a pasted line, which is not an error here. Ctrl+C and Ctrl+D on an empty
  line end the stream, which is the error `no API key was entered`, as the end of a non-terminal input is.
- Off a terminal the reader prints the prompt and reads a line as before.
- `Login` asks again after an empty key without calling the provider.

## Risks / Trade-offs

- A terminal without bracketed paste support sends a paste as typed keys; `Terminal` reads them as typed input, which
  is the same key.
