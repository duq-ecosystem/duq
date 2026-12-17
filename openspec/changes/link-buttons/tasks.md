## 1. Tests

- [x] 1.1 The pairing and the sign-in on a pseudo-terminal: the prompt, the buttons, the link and the hint on rows of
      their own in order; three hyperlinks with `id=duq-link`, the exact link and ST, the third around exactly the link
- [x] 1.2 `NO_COLOR`: the buttons, the link, the hint and the three hyperlinks, no colour, no QR code
- [x] 1.3 `TERM=dumb`: the prompt and the link only, no escape sequence
- [x] 1.4 The emulator test at 40, 80 and 120 columns: the link once without the hyperlink sequences, every hyperlink
      to the exact link, the rows under the buttons joined are the link
- [x] 1.5 The QR code under the hint

## 2. Code

- [x] 2.1 `internal/install/screen`: `styled.Link` writes the buttons, the link and the hint with the hyperlink
      sequences around the styled text (D-1, D-2), and the prompt and the link alone where the profile keeps no
      sequence (D-3)
- [x] 2.2 `docs/capabilities.md`: the row of `link-buttons`

## 3. Checks

- [x] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [x] 3.2 Pull request, merged by rebase when `ci` and `environment` of its commit are green

## 4. Production (by the owner)

- [x] 4.1 Cancelled by `signin-native-screens`, which removed Duq's Claude sign-in link, and by `link-without-buttons`,
      which removed the buttons: `The owner opens and copies the Claude sign-in link in GNOME Terminal`, and the pairing
      link the same way
