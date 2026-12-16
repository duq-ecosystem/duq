## 1. Pairing link

- [ ] 1.1 Unit test on a pseudo-terminal: the styled `Link` writes the OSC 8 sequence around the link, then the hint
  line on a row of its own (D-1, D-2)
- [ ] 1.2 Unit test: with `NO_COLOR` the styled `Link` keeps the hyperlink sequence and writes no colour
- [ ] 1.3 Unit test: with `TERM=dumb` the styled `Link` writes the link and the hint and no escape sequence
- [ ] 1.4 Unit test: the plain `Link` writes `<prompt>: <link>` and a line end, with no escape sequence
- [ ] 1.5 Extend the test of the styled pairing (link, duck, owner) with the hint line
- [ ] 1.6 `internal/install/screen`: the constant `linkHint`; `styled.Link` renders the link with
  `lipgloss.Style.Hyperlink` and prints the hint dim

## 2. Sign-in hint

- [ ] 2.1 Unit test: the styled `LinkHint` shows the hint on a row of its own; the plain `LinkHint` writes nothing
- [ ] 2.2 Unit test in `internal/install`: `linkHint` over every registered adapter calls `LinkHint` exactly when
  `Setup.Link` is set
- [ ] 2.3 `internal/engine`: the field `Setup.Link`; set by the adapters `claude` and `antigravity`
- [ ] 2.4 `internal/install/screen`: the method `LinkHint` of `Screen`, styled and plain
- [ ] 2.5 `internal/install`: `Run` gets the configured adapter from the registry; `signIn` calls `linkHint` before
  the `duq login` dialogue of a signed-out engine (D-3)

## 3. Verification

- [ ] 3.1 Build, lint, image, tests, OpenSpec validation, gitleaks
- [ ] 3.2 On the production server, from GNOME Terminal on the owner's desktop over SSH, without an owner paired: the
  pairing link with the hint line under it; Ctrl+click opens the bot's page; right-click, Copy Link and paste give
  exactly the link; following it pairs the owner
- [ ] 3.3 On the production server, inside tmux without the `hyperlinks` terminal feature: the pairing link shown
  whole as text, with no stray characters
- [ ] 3.4 On the production server, from GNOME Terminal over SSH, with the engine `claude` signed out: the hint line
  above the CLI's sign-in; Ctrl+click on the CLI's link opens the claude.ai authorization page; the code ends the
  install with `Duq is installed.`
- [ ] 3.5 On the production server, from GNOME Terminal over SSH narrower than the Claude CLI's link: right-click,
  Copy Link and paste give the whole link on one line
- [ ] 3.6 On the production server, from GNOME Terminal over SSH, with the engine `antigravity` signed out: the hint
  line above the CLI's sign-in; Ctrl+click on the CLI's link opens the Google sign-in page
- [ ] 3.7 On the production server, with the engine `native` signed out: no hint line before
  `API key of the model provider:`
- [ ] 3.8 Production is back on its engine and its owner after the checks, and answers the owner's message
