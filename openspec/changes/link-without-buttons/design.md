## Context

`link-buttons` (D-1) drew a link as the prompt, a row of two buttons, the link, the hint and the QR code, with three
OSC 8 hyperlinks of the one id `id=duq-link`. The owner removed both buttons.

## Decisions

### D-1. The rows of a link

`styled.Link` writes, through the screen's `colorprofile.Writer`:

```
<prompt>:
<link>
Ctrl+click opens the link · right-click copies it
<QR code>
```

The link is `Foreground(accent)` inside the one hyperlink of `link-buttons` D-2, unchanged; the hint is one line in
`dim`, unchanged. The constants `openButton` and `copyButton` are removed. `linkRows` becomes 5: the prompt, the link,
the hint and two rows of what follows.

### D-2. Everything else

The hyperlink sequence, its id and terminator, the dumb terminal (D-3 of `link-buttons`), the plain screen (D-4) and the
QR code are unchanged.

## Testing

On a pseudo-terminal read by `github.com/vito/midterm`:

- The prompt, the link and the hint are rows of their own in this order, and no row holds a button.
- The output holds exactly one hyperlink, opened with `id=duq-link` and the exact link, ended by ST, closed, around
  exactly the link.
- At 40, 80 and 120 columns: the rows under the prompt joined are the link, as before.
- `NO_COLOR`: the link, the hint and the one hyperlink, no colour, no QR code.
- The QR code fits on a terminal one row shorter than before.

On production, by the owner: a Ctrl+click on the pairing link and its right-click `Copy Hyperlink Address` in GNOME
Terminal.
