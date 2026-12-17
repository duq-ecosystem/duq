## Context

The owner's terminal is the terminal panel of the Claude desktop application 18.35363.2 for Linux
(`/usr/lib/claude-desktop`). Its interface is the Electron bundle `resources/ion-dist.asar`; the facts below were read
from its minified code (extracted with `npx @electron/asar extract`, read only). File names are those of that version.

- **Terminal.** xterm.js changed by Anthropic, with the add-ons fit, unicode11 and webgl
  (`third-party-notices.txt`). No WebLinksAddon and no ClipboardAddon.
- **Plain URLs.** `assets/v1/c9ca6a1ab-*.js` registers its own link provider with the pattern
  `/(https?|HTTPS?):[/]{2}[^\s"'!*(){}|\\\^<>`]*[^\s"':,.!?{}|\\\^~\[\]`()<>]/`, joining soft-wrapped rows, and skips a
  match any cell of which is dim or invisible (`e.isInvisible()!==0||e.isDim()!==0`). Its `activate` calls the opener
  unless the click has no modifier and a selection exists: `activate:(e,r)=>{l(t,e)||n(r,e)}`. No confirmation.
- **OSC 8 hyperlinks.** The same module's `linkHandler`, set by `assets/v1/c6bf19e8f-*.js`
  (`let S=sn(l,x,e=>w.formatOpenLinkPrompt?.(e));l.options.linkHandler=S`), asks first:
  `o(e,s,n)&&t(s.href,r)` with `o` = `i.confirm(r(t))`, and the prompt is ``Open link?\n\nHost: {host}\n{href}``.
  xterm's own OSC link provider is registered first, so on an OSC 8 link it wins over the plain-URL provider.
- **Opening.** `assets/v1/cc6e65d4b-*.js`: for an `http(s)` link, a click without a modifier
  (`C0(e)` = `e.metaKey||e.ctrlKey||e.shiftKey||e.altKey`) on a host other than claude.ai, anthropic.com and a few
  listed services opens it in the built-in browser pane (`setPendingPreviewLinkUrl`); otherwise
  `containerLinkOpener?.open(s)||a(s)`, which is `window.open(…,"_blank","noopener,noreferrer")`, the system browser.
- **OSC 52.** Not handled: the only `registerOscHandler` calls are xterm's own (0, 1, 2, 4, 8, 10–12, 104, 110–112) and
  the panel's 133 (`assets/v1/ca055e452-*.js`).
- **Copying.** `c6bf19e8f-*.js`: `(e.metaKey||e.ctrlKey&&e.shiftKey&&!e.altKey||a)&&Re(e,"c","KeyC")&&…&&l.hasSelection()`
  then `navigator.clipboard.writeText(ba(l.getSelection()))`, `a` being Ctrl alone on Windows. `copyOnSelect` is a
  setting, `e.copyOnSelect===!0`, off by default. A triple-click is xterm's line selection, which takes the soft-wrapped
  rows of the line.
- **Mouse reporting.** The installer's programs (Bubble Tea, huh) turn on no mouse reporting, so the panel's clicks and
  selections stay the panel's.

The common terminals detect a visible URL and open it with Ctrl+click (GNOME Terminal, Windows Terminal, VS Code,
kitty) or Cmd+click (iTerm2, Terminal.app), select a line with a triple-click, and copy with Ctrl+Shift+C on Linux
and Windows and Cmd+C on macOS.

## Decisions

### D-1. The link is plain text alone on its line

`styled.Link` writes `<prompt>:\n<link>\n<hint line 1>\n<hint line 2>\n<QR code>` through the `colorprofile.Writer`,
the link styled `lipgloss.NewStyle().Foreground(accent)` with no `Hyperlink`. The accent colour is not dim, so the
panel's provider makes it a link; with no OSC 8 sequence its click opens without the dialog. Nothing else is on the
link's line, so a triple-click selects exactly the link, all its wrapped rows included, and the copy holds no line
break. The terminal wraps a link longer than the line; Duq inserts no break.

### D-2. Two hint lines

The constant `linkHint` of `internal/install/screen` becomes the two lines
`Open the link: Ctrl+click it (Cmd+click on macOS).` and
`Copy the link: triple-click it, then press Ctrl+Shift+C (Cmd+C on macOS).`, each shorter than 80 columns. Ctrl+click
is named, not a plain click, because Ctrl+click opens the system browser in the panel and in every terminal above,
while a plain click opens the panel's built-in pane or nothing. The styled screen prints them dim, under the link and
by `LinkHint` before an engine's own sign-in. Before the Antigravity CLI's sign-in the CLI's URL is indented by two
spaces; a triple-click copies them too, which a browser's address bar drops.

### D-3. The QR code's room

`linkRows` becomes 6: the prompt, the link, the two hint lines, and two rows of what follows. The code is drawn when
the terminal has at least as many columns as the code with its quiet zone and at least its rows plus 6.

## Risks / Trade-offs

- A terminal whose URL detection is off shows the link as text only; the copy line still holds.
- A plain click in the panel opens a pairing link in the built-in browser pane; the hint names Ctrl+click, which opens
  the system browser.
