## 1. Removal of the dialogue in the channel

- [x] 1.1 Revert `channel-setup`; keep the three adapters' `Login(ctx, cfg, engine.Dialogue)`, the Antigravity and
      Claude screen readers with their contract tests, migration `0005` and `DUQ_DEFAULT_CHANNEL`
- [x] 1.2 Remove `engine.Questions`, `engine.Progress`, `engine.Step`, `engine.Outcome`; `ErrSignedOut` names the
      install command again
- [x] 1.3 Migration `0006_drop_sign_in_questions.sql`, with a test that the migrated database holds no such table
- [x] 1.4 Delete `proto/duq/signin/v1/progress.proto` and its generated code, and name it under `FILE_NO_DELETE`
- [x] 1.5 Remove `channel.Setup`, `Channel.Delete`, `Inbound.Message`, `Inbound.Sent`, `bus.Publish`, `bus.Subscribe`,
      `Screen.Follow`, `internal/questions/postgres`, and the core's reading of the sign-in limits

## 2. The sign-in on the terminal

- [x] 2.1 `screen.SignIn` with `Link(ctx, prompt, link)` and `Ask(ctx, question)`; `Pairing.Link` takes the context;
      one `Link` of each screen serves both
- [x] 2.2 `Ask` of the styled sign-in keeps the field with `The answer is empty.`; the plain one asks again
- [x] 2.3 `duq login` runs one attempt through `screen.ForSignIn`; the adapters' questions are field titles
- [x] 2.4 The installer signs a signed-out engine in before it starts the stack, without the hint above a CLI's link
- [x] 2.5 The emulator test of every form of link at 40, 80 and 120 columns, through the sign-in and the pairing

## 3. The greeting

- [x] 3.1 `agent.New` takes the default channel's name; `Start` signals the greeting; nothing asks whether the engine is
      signed in
- [x] 3.2 The core refuses a default channel it does not run
- [x] 3.3 `version-greeting`'s spec names the terminal sign-in

## 4. Documents and checks

- [x] 4.1 `README.md`, `AGENTS.md`, `docs/architecture.md`, `docs/capabilities.md`, `deploy/.env.example`
- [x] 4.2 Build, lint, Buf, image, all tests, govulncheck, gitleaks, OpenSpec validation
- [x] 4.3 Pull request, merged by rebase when `ci` and `environment` of its commit are green

## 5. Production (by the owner)

- [x] 5.1 The Claude and Antigravity sign-ins on Duq's screen and the copy of the Claude link in the panel cancelled by
      `signin-native-screens`, which moved both sign-ins onto their CLIs' own screens; the rest verified. The scenarios
      without `Pipeline:` on the production installation: the Claude and Antigravity sign-ins on the terminal, the copy
      of the link in the desktop application's terminal panel, a refused native key, the greeting
