# Tasks

## 1. Core

- [x] 1.1 `CheckToken` returns every error of `getMe` (D-3); test `TestCoreStopsWhenTelegramCannotBeAskedAtStart`.
- [x] 1.2 `take` returns the send error of the fixed reply (D-4); test `TestUnsentFixedReplyLeavesTheUpdateUnconfirmed`.
- [x] 1.3 `greet` returns the send error (D-2); test `TestUndeliveredGreetingStopsTheStart`.
- [x] 1.4 `deliver` returns the send error (D-1); test `TestUndeliveredAnswerStopsTheCore`.

## 2. Engines

- [x] 2.1 `engine.ErrNoUsage` in all three adapters (D-5); tests `TestEngineReportsAnAnswerWithoutUsage` of `claude`
  and `native`.
- [x] 2.2 `claude.Login` checks the token by one step (D-6).

## 3. Sign-in and installer

- [x] 3.1 `duq login --status` exits with 2 on an error (D-7); test `TestLoginStatusReportsAnError`.
- [x] 3.2 The closing line `Duq is installed.`

## 4. Pipeline

- [x] 4.1 The step that builds the image before the tests; the stack test uses it (D-8); `AGENTS.md` commands.

## 5. Production

- [ ] 5.1 Verify on production the scenarios that need the real Telegram and the real CLI, then archive.
