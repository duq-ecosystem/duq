## 1. Port and screen

- [x] 1.1 Unit test on a pseudo-terminal: the styled sign-in shows the prompt, the link as one hyperlink, the hint and
  the question on rows of their own, and `Code` returns the typed code
- [x] 1.2 Unit test: an empty answer keeps the styled field with `The code is empty.`; the plain `Code` asks again
  after an empty line; both return the code that follows
- [x] 1.3 Unit test: Ctrl-C in the styled field returns `ErrInterrupted`
- [x] 1.4 `internal/engine`: the interface `Screen` and the field `Stdio.Screen` (D-1)
- [x] 1.5 `internal/install/screen`: `SignIn`, `ForSignIn`, styled and plain `Code`; `pairingRows` renamed `linkRows`
  (D-2)

## 2. Adapter

- [x] 2.1 Unit test on recorded bytes of the CLI 2.1.351: the link is the whole target of the first OSC 8 sequence,
  on a wide and on a narrow terminal, with either terminator
- [x] 2.2 Unit test on the recorded refusal: its text is read off the screen; the screen with the link holds no refusal
- [x] 2.3 `internal/engine/claude`: `Login` runs the CLI unseen, shows the link, asks the code, waits for the outcome
  (D-3); `Setup.Link` removed
- [x] 2.4 Update the hint test of `internal/install` if its expectation names the adapters' links differently
- [x] 2.5 `cmd/duq`: `duq login` passes `screen.ForSignIn` and maps `screen.ErrInterrupted` (D-4)
- [x] 2.6 `openspec/changes/installer-links`: remove the Claude scenarios and tasks 4.5 and 4.6 (D-5)

## 3. Checks

- [x] 3.1 Build, lint, image, tests, OpenSpec validation, govulncheck, gitleaks
- [x] 3.2 With the real Claude CLI on the development machine, `duq login` on tmux: Duq's screen without the CLI's,
  and a made-up code ends it with `the Claude CLI refused the code: That code wasn't accepted. …`

## 4. Production verification

- [x] 4.1 Cancelled by `signin-native-screens`, which removed Duq's link and field of the Claude sign-in: from the
  owner's terminal over SSH, with the engine `claude` signed out: Duq's link, hint and field, none of the CLI's screen;
  the link opens the claude.ai authorization page; the code ends the install with `Duq is installed.`, and the owner's
  message is answered
- [x] 4.2 Cancelled by `signin-native-screens`, which removed Duq's link and field of the Claude sign-in: from the
  owner's terminal narrower than the link: mouse selection, copy and paste give the whole link on one line
- [x] 4.3 Cancelled by `signin-native-screens`, which removed Duq's link and field of the Claude sign-in: on a terminal
  of at least 45 × 30: the QR code under the hint opens the claude.ai authorization page on the phone
- [x] 4.4 Cancelled by `signin-native-screens`, which removed Duq's link and field of the Claude sign-in: Ctrl-C in the
  code field: the installer ends as interrupted, no CLI process is left in the core's container, no token is kept
- [x] 4.5 Cancelled by `signin-native-screens`, which removed Duq's link and field of the Claude sign-in: a made-up
  code: the installer ends with `the Claude CLI refused the code: …`
- [x] 4.6 Cancelled by `signin-native-screens`, which removed Duq's link and field of the Claude sign-in: production is
  back on its engine and its owner after the checks, and answers the owner's message
