## Context

`installer-links` drew the link as an OSC 8 hyperlink (`lipgloss.Style.Hyperlink`) with one hint line.
`link-open-copy` removed the hyperlink and drew the link as plain text in the accent colour, for one reason, read from
the bundle of the Claude desktop application's terminal panel (xterm.js): its `linkHandler` asks `Open link?` before it
opens an OSC 8 hyperlink, while its own link provider opens a visible plain URL without asking. Plain text lost nothing
in the other terminals, which detect a visible URL themselves.

That reason does not hold for this design:

- Clicks in that panel (by the owner, with xdotool, the opening seen as a new browser tab) showed that Ctrl+click opens
  a link to another host whether it is plain text or an OSC 8 hyperlink, and opens a link to claude.ai in neither form.
  On Ctrl+click, the way the hint names, the hyperlink loses nothing there against plain text.
- The visible link stays plain text alone on its logical line, so the panel's own link provider and a triple-click with
  Ctrl+Shift+C work on it as before; the hyperlink only adds the terminal's own Open and Copy actions where the terminal
  has them.
- In GNOME Terminal 3.52 (VTE 0.76) an OSC 8 hyperlink opens on Ctrl+click, claude.ai included, and its right-click menu
  holds `Open Hyperlink` and `Copy Hyperlink Address`. That copy is the copy button the owner asked for; OSC 52 is not
  executed there.

## Decisions

### D-1. The rows of a link

`styled.Link` writes, through the screen's `colorprofile.Writer`:

```
<prompt>:
[ Open ]  [ Copy link ]
<link>
Ctrl+click opens the link · right-click copies it
<QR code>
```

Each button is its text styled `lipgloss.NewStyle().Background(accent).Foreground(qrDark)`, the black of the colour
cube on the beak's orange; the two are separated by two spaces. The link is styled `Foreground(accent)` as before, alone
on its line, with no break Duq inserts: the terminal wraps it. The hint is one line in `dim`. `linkRows` stays 6: the
prompt, the buttons, the link, the hint and two rows of what follows. The two hint lines of `link-open-copy` are gone.

### D-2. The hyperlink sequence

Duq writes each hyperlink itself, around the text lipgloss styled, so that no styling or width code of lipgloss sees,
cuts or re-wraps the sequence:

```
ESC ] 8 ; id=duq-link ; <link> ESC \   <styled text>   ESC ] 8 ; ; ESC \
```

The terminator is ST (`ESC \`), the form checked in GNOME Terminal. The three hyperlinks of one link (the two buttons
and the link's line) carry the one parameter `id=duq-link`. By the OSC 8 convention cells are one link when both the id
and the URI are equal, so the link's wrapped rows are one link, and the links of the pairing and of a sign-in shown in
one session stay distinct by their URI. `colorprofile.Writer` passes OSC sequences through for every profile that keeps
escape sequences (it rewrites only SGR); with `NO_COLOR` the colours go and the hyperlinks stay.

### D-3. A terminal that keeps no escape sequence

Where the detected profile is `NoTTY` or below (`TERM=dumb`), the writer strips every sequence, so the buttons would be
text that does nothing and the hint would be untrue. There `Link` writes the prompt and the link only, as it already
omits the QR code where the profile shows no colours.

### D-4. The plain screen

Unchanged: `<prompt>: <link>` and a line end, no escape sequence.

## Testing

On a pseudo-terminal read by `github.com/vito/midterm`:

- The prompt, the buttons, the link and the hint are rows of their own in this order, for the pairing and the sign-in.
- The output holds exactly three hyperlinks; each opens with `id=duq-link` and the exact link and ends with ST, and is
  closed; the text of the third, without its colour, is exactly the link.
- At 40, 80 and 120 columns, for the three forms of link: with the hyperlink sequences taken out, the output holds the
  link once as one run of characters; the rows under the buttons joined are the link and stay the same after the wait;
  no mouse tracking mode or alternate screen is turned on.
- `NO_COLOR`: the buttons, the link and the hint, the three hyperlinks, no colour, no QR code.
- `TERM=dumb`: the prompt and the link, no escape sequence, no buttons, no hint, no QR code.
- The QR code is under the hint, and is drawn only where it fits, as before.

On production, by the owner: a click on each button and on the link in GNOME Terminal.
