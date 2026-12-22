## Why

The project owner requires a client for the user: a minimal Telegram Mini App over the client interface, which
shows what Duq can do today and gains a screen with every capability to come. The owner uses Duq by words and voice
and at most presses buttons in the client; nobody types the debugging commands.

## What Changes

- New: the Mini App, a page the core serves over its hub link at its client origin (`client-interface`), which
  Telegram opens from the bot's menu button, set by the core at its start, and from the buttons Duq sends.
- Its screens cover what the debugging commands cover: the connected servers; one server with its tools and their
  states, its key, its sign-in, refreshing and removing; the catalogue with its search and connecting; the engine
  and its switch.
- It calls only `ClientService`, by a client generated from `proto/duq/client/v1`.

## What is stored

Nothing. The Mini App keeps nothing in the browser.

## What is deliberately absent

- The conversation, the journal and the approvals: they stay in the chat.
- A UI kit: Telegram's own kit for React has had no release for over a year. The page is styled by the theme
  variables Telegram gives it and uses Telegram's own main and back buttons.
- A test that drives Telegram or imitates it (`A-14`); the page in the real Telegram is verified on production.

## Capabilities

### New Capabilities

- `mini-app`: the client of Duq in Telegram.

### Modified Capabilities

None.

## Impact

- Depends on `client-interface`, which depends on `sign-in-return`.
- New directory `web/`: the page in TypeScript with Preact, built by Vite; `proto/buf.gen.yaml` generates its client
  (`@bufbuild/protobuf`, `@connectrpc/connect-web`) into `web/src/gen`.
- `Dockerfile` (a stage that builds `web/dist`), new package `internal/webapp` that embeds it, `cmd/duq`
  (the handler of the hub link serves it), `internal/channel` and `internal/channel/telegram` (the menu button),
  `.github/workflows/ci.yaml` and `build/ci/Dockerfile` (Node.js, the page's tests and the check that the generated
  client is current), `AGENTS.md`, `README.md`, `docs/architecture.md`.
- New dependencies, all MIT or Apache-2.0: Node.js in the build and in the pipeline, `vite`, `typescript`,
  `preact`, `vitest`, `@testing-library/preact`, `@bufbuild/protobuf`, `@connectrpc/connect-web`,
  `@bufbuild/protoc-gen-es`; Telegram's script `telegram-web-app.js`, loaded from `telegram.org` as its documents
  require.
