## 1. Tests

- [x] 1.1 The pairing on a pseudo-terminal: the prompt, the link and the hint on rows of their own in order, no button;
      one hyperlink with `id=duq-link`, the exact link and ST, around exactly the link
- [x] 1.2 `NO_COLOR`: the link, the hint and the one hyperlink, no colour, no button, no QR code
- [x] 1.3 The emulator test at 40, 80 and 120 columns: the rows under the prompt joined are the link
- [x] 1.4 The QR code is drawn on a terminal exactly as large as the prompt, the link, the hint, two rows and the code

## 2. Code

- [x] 2.1 `internal/install/screen`: `styled.Link` without the row of buttons, the button constants removed, `linkRows`
      5 (D-1)
- [x] 2.2 `docs/capabilities.md`: the row of `link-without-buttons`

## 3. Checks

- [x] 3.1 Build, lint, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [x] 3.2 Pull request, merged by rebase when `ci` of its commit is green

## 4. Production (by the owner)

- [x] 4.1 `The owner opens and copies the pairing link by the link itself in GNOME Terminal`
