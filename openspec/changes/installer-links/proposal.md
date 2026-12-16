## Why

The owner ran the install command over SSH from a desktop terminal and reported two problems with the links the
installer shows: clicking a link does not open the browser, and copying it by mouse selection is awkward. Two links
appear during an install:

1. The pairing link `https://t.me/<bot>?start=<code>` of `duq pair`, drawn by `internal/install/screen`. It is printed
   as plain text in the accent colour. Whether it is a link at all is left to the terminal's own URL detection, and a
   terminal opens a detected URL only on a modified click: Ctrl+click in GNOME Terminal, the desktop's default
   terminal, where a plain click never opens a link. Nothing on the screen says so.
2. The sign-in link of the engine's CLI, drawn by the CLI itself inside the core's container. The Claude Code CLI
   already prints it as one OSC 8 hyperlink and offers `c to copy`, which sends the URL with OSC 52; GNOME Terminal does
   not implement OSC 52, so nothing is copied. The Antigravity CLI prints a plain URL of several hundred characters on
   one line, which the terminal wraps over several rows.

Neither link is broken in the bytes that reach the terminal; what the owner lacks is a link that is one link whatever
the width, and the knowledge of how the terminal opens and copies it. The design's Context records the evidence.

## What Changes

- The styled pairing prints the link as an OSC 8 terminal hyperlink whose target and text are the link, still in the
  accent colour, and under it the dim line `Ctrl+click a link to open it (Cmd+click on macOS), or right-click it and
  choose Copy Link.`
- On a terminal, before the sign-in dialogue of an engine whose sign-in shows a link, the installer prints the same dim
  line. An engine whose sign-in shows no link (it asks for a key) gets no such line.
- A terminal without hyperlink support shows the link as plain text, as now. A dumb terminal and a run without a
  terminal get the link as plain text without any escape sequence, as now.
- The links the engines' CLIs draw are left as the CLIs draw them.

## Capabilities

### New Capabilities

None. The change improves requirements of existing capabilities.

### Modified Capabilities

- `owner-identity`: the styled pairing shows the link as a terminal hyperlink with the line that says how to open and
  copy it; the plain pairing prints the link as text.
- `install`: the installer says how to open and copy the sign-in link before a sign-in dialogue that shows one.

## Impact

- `internal/install/screen`: `styled.Link` renders the link with `lipgloss.Style.Hyperlink` and prints the hint line;
  a new method `LinkHint` of `Screen` (styled: the dim line; plain: nothing).
- `internal/engine`: a new field `Setup.Link` of the engine port, set by the adapters `claude` and `antigravity`.
- `internal/install`: `Run` shows the hint before the sign-in dialogue of an adapter whose `Setup.Link` is set.
- Library: `charm.land/lipgloss/v2` `Style.Hyperlink` (already a dependency; it emits OSC 8 through
  `github.com/charmbracelet/x/ansi` `SetHyperlink`). No new dependency.
- Nothing is stored. No table, timer, retry, limit, cache, queue, flag of a command, filter or check is added.
- Deliberately absent:
  - A copy key sending the link with OSC 52: GNOME Terminal (VTE) does not implement OSC 52 and a terminal gives no
    answer to it, so the installer could not tell the owner whether anything was copied.
  - A QR code of the pairing link.
  - Reading, rewriting or re-printing the link a CLI draws: a filter over a vendor CLI's output, against `A-11` and the
    ban on filters; `FORCE_HYPERLINK` or other variables for the CLIs.
  - Detection of the terminal's hyperlink support: OSC 8 is ignored by a terminal without it, and the text stays.
  - Any change of the plain screen's lines.
