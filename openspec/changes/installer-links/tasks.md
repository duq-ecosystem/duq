## 1. Pairing link

- [ ] 1.1 Unit test on a pseudo-terminal: the styled `Link` writes the OSC 8 sequence around the link, then the hint
  line on a row of its own (D-1, D-2)
- [ ] 1.2 Unit test: with `NO_COLOR` the styled `Link` keeps the hyperlink sequence and writes no colour and no QR
  code
- [ ] 1.3 Unit test: with `TERM=dumb` the styled `Link` writes the link and the hint and no escape sequence and no QR
  code
- [ ] 1.4 Unit test: the plain `Link` writes `<prompt>: <link>` and a line end, with no escape sequence
- [ ] 1.5 Extend the test of the styled pairing (link, duck, owner) with the hint line
- [ ] 1.6 `internal/install/screen`: the constant `linkHint`; `styled.Link` renders the link with
  `lipgloss.Style.Hyperlink` and prints the hint dim

## 2. QR code of the pairing link

- [ ] 2.1 Unit test on a pseudo-terminal of 100 × 30: the rows under the hint, read as modules from their half-block
  characters, are the modules `qr.Encode` gives for the link at level L, with a quiet zone of 2 (D-2a)
- [ ] 2.2 Unit test: a terminal exactly as wide and as high as D-2a asks shows the code; one column narrower or one
  row shorter shows no half-block character
- [ ] 2.3 Add `github.com/boombuler/barcode` v1.2.0; allow it in the depguard rule `install-screen`
- [ ] 2.4 `internal/install/screen`: `styled.Link` draws the code under the hint where the profile shows colours and
  the terminal's size fits it (D-2a)

## 3. Sign-in hint

- [ ] 3.1 Unit test: the styled `LinkHint` shows the hint on a row of its own; the plain `LinkHint` writes nothing
- [ ] 3.2 Unit test in `internal/install`: `linkHint` over every registered adapter calls `LinkHint` exactly when
  `Setup.Link` is set
- [ ] 3.3 `internal/engine`: the field `Setup.Link`; set by the adapters `claude` and `antigravity`
- [ ] 3.4 `internal/install/screen`: the method `LinkHint` of `Screen`, styled and plain
- [ ] 3.5 `internal/install`: `Run` gets the configured adapter from the registry; `signIn` calls `linkHint` before
  the `duq login` dialogue of a signed-out engine (D-3)

## 4. Verification

- [ ] 4.1 Build, lint, image, tests, OpenSpec validation, gitleaks
- [ ] 4.2 On the production server, from GNOME Terminal on the owner's desktop over SSH, without an owner paired: the
  pairing link with the hint line under it; Ctrl+click opens the bot's page; right-click, Copy Link and paste give
  exactly the link; following it pairs the owner
- [ ] 4.3 On the production server, from GNOME Terminal of 80 × 24 over SSH, without an owner paired: the QR code
  under the hint; the phone's camera opens the bot in Telegram with the start code, and following it pairs the owner
- [ ] 4.4 On the production server, inside tmux without the `hyperlinks` terminal feature: the pairing link shown
  whole as text, with no stray characters
- [ ] 4.5 On the production server, from GNOME Terminal over SSH, with the engine `claude` signed out: the hint line
  above the CLI's sign-in; Ctrl+click on the CLI's link opens the claude.ai authorization page; the code ends the
  install with `Duq is installed.`
- [ ] 4.6 On the production server, from GNOME Terminal over SSH narrower than the Claude CLI's link: right-click,
  Copy Link and paste give the whole link on one line
- [ ] 4.7 On the production server, from GNOME Terminal over SSH, with the engine `antigravity` signed out: the hint
  line above the CLI's sign-in; Ctrl+click on the CLI's link opens the Google sign-in page
- [ ] 4.8 On the production server, with the engine `native` signed out: no hint line before
  `API key of the model provider:`
- [ ] 4.9 Production is back on its engine and its owner after the checks, and answers the owner's message
