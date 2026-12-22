## Context

`client-interface` serves `ClientService` by ConnectRPC on the handler of the hub link, reached by the owner's
phone at the installation's client origin `https://<link id>.<host of DUQ_HUB_URL>`, and checks every request by
Telegram's launch data. The installation has no public address of its own. A Mini App is a page that loads `https://telegram.org/js/telegram-web-app.js`, which gives
it `window.Telegram.WebApp`: the launch data (`initData`), the theme as the CSS variables `--tg-theme-*`, the main
and the back button, `showConfirm`, `openLink`, and the event `activated` when the owner returns to it. A page is
opened by a button `web_app` of a message or by the chat's menu button, which a bot sets by `setChatMenuButton`,
with no step in BotFather.

## Goals / Non-Goals

**Goals:** every action of the client interface has its place on a screen; the page holds no logic of the core;
a new capability adds a screen and nothing else.

**Non-Goals:** see the proposal.

## Decisions

### D-1. The page and its build

`web/` is a Vite project in TypeScript with Preact. `buf generate` writes the client of `ClientService` into
`web/src/gen`; the pipeline fails when the generated files differ from the committed ones. A stage of `Dockerfile`
on the Node.js image of the mirror runs `npm ci` and `vite build`; `internal/webapp` embeds `web/dist` with
`go:embed`, and the handler of the hub link serves it at `/`, beside the path of `ClientService`. Page and
interface share the client origin, so no cross-origin rule is needed.

### D-2. The transport

One module, `web/src/api.ts`, makes the ConnectRPC transport with an interceptor that sets
`Authorization: tma <initData>`; nothing else of the page calls `fetch`. A method's error is shown as its text in
Telegram's popup.

### D-3. The screens

Routing is by the fragment of the address, so the buttons Duq sends open a screen directly.

| Fragment | Screen | Methods |
|---|---|---|
| `#/` | The connected servers with their state; the entries `Add a server` and `Engine` | `ListConnectors` |
| `#/connectors/<name>` | The server: its title and what runs it; its tools, each with a three-way switch `asks`, `free`, `off`; when it waits for a key, the field of the key and the main button `Save`; when it waits for a sign-in, the main button `Sign in`; `Refresh`; `Remove`, after Telegram's confirmation | `ListConnectors`, `SetTools`, `GiveKey`, `Connect`, `RefreshConnector`, `RemoveConnector` |
| `#/add` | A search field; the shipped servers first, then the catalogue's, each of those with the label `Not checked by Duq`; a press connects and opens the server's screen | `SearchConnectors`, `Connect` |
| `#/engine` | The engines, the present one marked; a press switches, after Telegram's confirmation, and the screen says that Duq restarts | `GetEngine`, `SwitchEngine` |

`Sign in` opens the link of the outcome by `openLink`; on `activated` the screen reads the server again. The back
button of Telegram returns to `#/`.

### D-4. The look

Only the variables `--tg-theme-*` colour the page; the layout is one column of rows, as Telegram's own settings.
The texts are English, as Duq's are.

### D-5. The menu button

`channel.Clients` (of `client-interface`) gains `SetClient(ctx, address, label string) error`; the agent calls it
at its start for the owner's account with the label `Duq`, and the Telegram adapter calls `setChatMenuButton` with
a `web_app` button of the client origin.

### D-6. Tests

Vitest with `@testing-library/preact`: each screen is rendered over a transport of the test that records the calls
(`createRouterTransport` of ConnectRPC), with `window.Telegram.WebApp` set to an object of the test. They run in
the pipeline as `npm test`. A unit test of `internal/webapp` requires the embedded `index.html`. The page in the
real Telegram is verified on production.

## Risks / Trade-offs

- Node.js enters the build and the pipeline → the price of a page; it is not in the image that runs.
- Telegram's script is loaded from `telegram.org` → required by Telegram for a Mini App.

## Migration Plan

Deploy after `client-interface`. The menu button appears at the core's next start.
