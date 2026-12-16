## Why

The project owner ran the installer on a real server. The engine question was a numbered list and `Engine [1-3]:`
with typed input; the token question was a bare line; Docker Compose and the vendor installers filled the screen with
their progress. The installer looked unfinished. The pairing line `Open <link> and press Start.` was also wrong:
following the link in Telegram already presses Start.

## What Changes

- On a terminal (standard input and standard output both terminals) the installer shows a styled dialogue: the
  wordmark `Duq` and one dim line; the token as an input field with a description and its error under the field; the
  engine as a menu chosen with the arrow keys, each engine with one line of description; every long step as an
  animated duck followed by `✓ <step>`, its output captured and shown, after `✗ <step>`, only when the step fails; the
  final `✓ Duq is installed.` with the dim line `It has written to you in Telegram.`
- Without a terminal (the deployment, the tests) the installer prints exactly the lines it prints today.
- `duq pair` prints `Open this link in Telegram: <link>` instead of `Open <link> and press Start.`
- `install.sh` pulls the image with `docker pull --quiet` and prints nothing of its own on success.
- `docker compose run` of the pairing and of the sign-in passes `--progress quiet`: their dialogues show no progress
  lines of Docker Compose.
- Every engine adapter names one line that describes it, shown in the menu.

## Capabilities

### New Capabilities

None. The change is `installer-ui`, a row of the capability map that changes the capability `install`.

### Modified Capabilities

- `install`: a styled dialogue on a terminal and the plain lines without one; the engine menu; the pairing line; the
  interrupt at the engine menu; `install.sh` quiet on success.
- `owner-identity`: the pairing line `Open this link in Telegram: <link>`.

## Impact

- New package `internal/install/screen`: the installer's terminal, with a styled and a plain implementation.
- `internal/install`: asks through the screen; runs the runtime installer, the database start, the stack start and the
  node installation as steps of the screen; the closing line through the screen.
- `internal/engine`: `Setup.Description`; each adapter names its own.
- `cmd/duq`: `install` chooses the screen and maps its interrupt to `duq: interrupted` and 130; `pair` prints the new
  line.
- `install.sh`, `README.md`, `.golangci.yaml`, `AGENTS.md`, `docs/architecture.md` (`A-3`), `docs/capabilities.md`.
- New dependencies, all of the Charm stack and maintained: `charm.land/huh/v2` (questions), `charm.land/bubbletea/v2`
  and `charm.land/bubbles/v2` (the step's spinner), `charm.land/lipgloss/v2` (styles), with
  `github.com/charmbracelet/colorprofile` (colour detection, already a dependency of lipgloss) named for the lines
  printed outside a program.
- Nothing is stored. No table, timer, retry, limit or cache.
- Deliberately absent: a styled screen without a terminal; any change of what is asked, of the order of the steps, of
  their skipping rules or of the files written; a protocol between `duq pair` and the installer: the pairing and the
  sign-in dialogues pass through unchanged.
- Archive order: the delta of `owner-identity` and the modified requirements that `owner-identity` and `claude-signin`
  add (`The installer pairs the owner`, `An interrupt ends the installer at a question`) exist in `openspec/specs/`
  only once those changes are archived; this change is archived after them.
