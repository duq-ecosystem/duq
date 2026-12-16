## Context

What reaches the owner's terminal, found by reading the code and running the CLIs on a pseudo-terminal with the
environment their adapters give them:

- **Pairing link.** `cmd/duq` `Pair` calls `screen.Pairing.Link("Open this link in Telegram", link)`. `styled.Link`
  writes `<prompt>:\n<link in SGR 214>\n\n` through a `colorprofile.Writer`. The link is about 45 characters, on a row
  of its own, with no hyperlink sequence. A terminal makes it a link only by its own URL detection. GNOME Terminal
  (VTE), the default terminal of the desktop the owner used, opens a detected URL or an OSC 8 hyperlink only on
  Ctrl+click or from its right-click menu (`Open Link`, `Copy Link`); a plain click does nothing, by design
  (help.gnome.org/gnome-terminal/txt-links.html; the OSC 8 specification advises against opening on a plain click:
  gist.github.com/egmontkob/eb114294efbcd5adb1944c9f3cb5feda).
- **Claude sign-in link.** `claude.Login` runs `<CLI> setup-token` on a pseudo-terminal the adapter owns and copies
  its output unchanged to the owner's terminal (`onTerminal`), through `docker compose run` with a terminal and SSH.
  The CLI 2.1.335, run with the adapter's environment (no `TERM`), prints the URL as one OSC 8 hyperlink with an `id`
  (`ESC]8;id=…;https://claude.ai/oauth/authorize?…BEL<url>ESC]8;;BEL`); since 2.1.330 the URL is about 90 characters
  (CHANGELOG: "the claude.ai sign-in link … is now much shorter"; 2.1.202: the sign-in URL "is now emitted as a single
  hyperlink"). Pressing `c` sends `ESC]52;c;<base64 url>BEL` and shows `(Sent via OSC 52 · select the URL manually if
  paste fails)`. VTE does not implement OSC 52 (gitlab.gnome.org/GNOME/vte/-/issues/2495, open since 2018), so in
  GNOME Terminal nothing is copied. Production runs CLI 2.1.350.
- **Antigravity sign-in link.** `antigravity.Login` runs `agy login --no-browser` with the installer's terminal as its
  standard streams. The CLI 1.5.30 prints `Open this URL in a browser to sign in with Google:`, an empty line, and the
  Google OAuth URL of several hundred characters indented by two spaces on one line, without OSC 8; the terminal wraps
  it over several rows.
- Neither CLI has a flag or variable that prints the URL for a machine (`agy login --help`, `claude setup-token
  --help`).
- OSC 8 support: GNOME Terminal (VTE 0.50+), Konsole (off by default), Windows Terminal 1.4+, iTerm2 3.1+, kitty
  0.19+, WezTerm, foot 1.7+, Ghostty, Alacritty 0.11+, VS Code 1.72+; tmux 3.4+ only with
  `terminal-features "*:hyperlinks"`; GNU screen does not (github.com/Alhadis/OSC8-Adoption). A terminal without
  support ignores the sequence and shows the text. Docker's terminal and SSH pass the bytes unchanged.

## Decisions

### D-1. The pairing link is an OSC 8 hyperlink

`styled.Link` renders the link with `lipgloss.NewStyle().Foreground(accent).Hyperlink(link).Render(link)`
(`charm.land/lipgloss/v2` v2.1.1, already a dependency). Lipgloss wraps the styled text in
`ansi.SetHyperlink(link)` … `ansi.ResetHyperlink()` (`ESC]8;;<link>BEL` … `ESC]8;;BEL`), without parameters. The text
is written through the existing `colorprofile.Writer`: on a terminal of any colour profile it passes the hyperlink
sequence unchanged and downsamples only SGR, so `NO_COLOR` keeps the hyperlink and drops the colour; with `TERM=dumb`
(profile `NoTTY`) it strips every escape sequence and leaves the link's text. No `id` parameter: the link is one
uninterrupted run of cells, which a terminal treats as one link also when it wraps.

### D-2. One hint line

`internal/install/screen` holds the one constant `linkHint`:
`Ctrl+click a link to open it (Cmd+click on macOS), or right-click it and choose Copy Link.` The styled screen prints
it in the dim colour on a line of its own. `styled.Link` prints it right under the link, before the empty line. The
plain screen never prints it: without a terminal nobody clicks, and the plain screen prints nothing of its own.

### D-3. The hint before a sign-in that shows a link

- `engine.Setup` gets the field `Link bool`: the runtime's sign-in shows a link the owner opens in a browser. The
  adapters `claude` and `antigravity` set it; `native` does not (its sign-in asks for a key).
- `screen.Screen` gets the method `LinkHint() error`: the styled screen prints `linkHint` dim on a line of its own;
  the plain screen prints nothing.
- `install.Run` takes the engine's name from the configuration `configure` returned (`DUQ_ENGINE`), gets its adapter
  from `registry.Get`, and passes it to `signIn`. When the status command answers that the engine is signed out,
  `signIn` calls `linkHint(o.Screen, adapter)` before it runs the `duq login` dialogue; `linkHint` calls
  `LinkHint()` of the screen when `adapter.Setup.Link` is set and does nothing otherwise. A signed-in engine shows no
  hint.
- The hint is printed by the installer, above the CLI's dialogue, so it names no runtime and parses nothing a CLI
  prints (`A-11`, `A-14`).

### D-4. The links the CLIs draw are not touched

The Claude CLI's link is already one OSC 8 hyperlink; its `c to copy` stays, and in a terminal without OSC 52 the CLI
itself tells the owner to select the URL. The Antigravity CLI's link stays plain text: a terminal's URL detection or
the right-click menu is the way to it. Making it a hyperlink would need the adapter to read and rewrite the CLI's
output, a filter over a vendor's output that this change does not take.

## Alternatives (not taken; the owner decides)

- **Copy key with OSC 52** (`tea.SetClipboard` of `charm.land/bubbletea/v2`, no new dependency) in the pairing wait:
  `c` puts the link on the clipboard of a terminal that implements OSC 52 (kitty, WezTerm, iTerm2 with the option on,
  Windows Terminal, foot, Alacritty; tmux with `set-clipboard`). Cost: it does nothing in GNOME Terminal, the owner's
  terminal, nor in Konsole; the terminal sends no answer, so the screen can only say that it was sent; it cannot cover
  the CLIs' links, whose dialogues own the keyboard.
- **QR code of the pairing link** (a new dependency, for example `github.com/mdp/qrterminal/v3`): the phone's camera
  opens the bot in Telegram with no click and no copy, in any terminal with Unicode block characters. Cost: a new
  dependency, about 25 rows of screen, and it fits only the pairing link: a sign-in link must be opened where the
  code is then pasted back.
- **Rewriting the Antigravity link as OSC 8**: the adapter passes the CLI's output through a writer that wraps the URL
  in a hyperlink. Cost: a filter over a vendor's output, which breaks when the CLI changes its text, and `A-11` keeps
  it inside the adapter.
- **A plain click that opens the link**: not possible; the terminal decides it, and GNOME Terminal requires Ctrl.

## Testing

- `internal/install/screen`, on a pseudo-terminal, reading the raw output besides the emulated screen:
  - the styled `Link` writes `ESC]8;;<link>BEL`, the link, `ESC]8;;BEL`, then the hint line; the screen shows the
    prompt, the link and the hint on rows of their own;
  - with `NO_COLOR` the hyperlink sequence is still written and no colour is;
  - with `TERM=dumb` the output holds the link and no escape sequence;
  - the styled `LinkHint` shows the hint line; the plain `LinkHint` writes nothing; the plain `Link` writes
    `<prompt>: <link>\n` and no escape sequence.
- `internal/install`: `linkHint` with each registered adapter, on a `screen.Screen` of the test that records its
  calls (Duq's own interface, not an outside system): `LinkHint` is called exactly when the adapter's `Setup.Link` is
  set. The test iterates the registry and names no adapter.
- Opening and copying a link in a real terminal is verified on the production installation by the owner.

## Risks / Trade-offs

- A terminal with a broken OSC 8 parser shows stray characters around the link. Known cases are VTE up to 0.48.1 and
  Windows Terminal up to 0.9 (2019 and earlier).
- The hint names Ctrl+click and Copy Link; a terminal with other bindings (Windows Terminal copies a selection on
  right-click and has no menu by default) makes part of the hint wrong there.
- A CLI that changes how it draws its link changes what the owner sees after the hint; the hint stays true for any
  link the terminal recognises.
