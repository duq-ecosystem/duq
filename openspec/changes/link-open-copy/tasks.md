## 1. Tests

- [x] 1.1 Unit test on a pseudo-terminal: the styled pairing link holds no `ESC]8;` sequence, the row under the prompt
  is exactly the link, and the two hint lines are the next two rows
- [x] 1.2 Unit test: with `NO_COLOR` the pairing link and the hint lines are there with no `ESC]8;`, no colour and no
  QR code; with `TERM=dumb` no escape sequence at all
- [x] 1.3 Unit test: the styled sign-in holds no `ESC]8;` and shows the prompt, the link alone, the two hint lines and
  the question on rows of their own in that order
- [x] 1.4 Unit test: the QR code is drawn on a terminal exactly as large as the code's rows plus 6, not one row shorter
  or one column narrower
- [x] 1.5 Unit test: the styled `LinkHint` shows the two hint lines on rows of their own

## 2. Code

- [x] 2.1 `internal/install/screen`: `styled.Link` renders the link without `Hyperlink` (D-1)
- [x] 2.2 `internal/install/screen`: `linkHint` is the two lines (D-2); `linkRows` is 6 (D-3)

## 3. Checks

- [x] 3.1 Build, lint, image, tests, OpenSpec validation, govulncheck, gitleaks

## 4. Production verification

- [x] 4.1 Cancelled by `link-buttons`, which replaced the two hint lines of the link: in the terminal panel of the
  Claude desktop application on Linux, over SSH, `duq pair` without an owner: the link alone on its row, the two hint
  lines; Ctrl+click opens the bot's page in the system browser without a dialog; following it pairs the owner
- [x] 4.2 Cancelled by `link-buttons`, which replaced the two hint lines of the link: there: triple-click on the pairing
  link, Ctrl+Shift+C, paste into the browser: exactly the link
- [x] 4.3 Cancelled by `signin-native-screens`, which removed Duq's link of the Claude sign-in: there, `duq login` with
  the engine `claude` signed out, on a panel narrower than the link: Ctrl+click opens the claude.ai authorization page;
  triple-click, Ctrl+Shift+C and paste give the whole link on one line; the code ends the sign-in
- [x] 4.4 On a terminal of at least 80 × 24: the QR code under the hint lines opens the bot in Telegram on the phone
- [x] 4.5 Production is back on its engine and its owner after the checks, and answers the owner's message
