## Context

`SignIns` (`internal/connectors/signin.go`) keeps the sign-ins under way by their `state`, built from
`DUQ_PUBLIC_URL`; `SignIns.ServeHTTP` is the callback of the public listener (`cmd/duq/public.go`).
`mcp.SignIn` runs the SDK's `auth.AuthorizationCodeHandler`, whose `RedirectURL` is any string and whose fetcher of
the authorization result is Duq's function. The installer asks the address and who serves it; `compose.yaml` has
the service `edge`.

`key-by-reply` gives the channel `Questions.Ask` and an inbound message its `ReplyTo`.

## Goals / Non-Goals

**Goals:** one way to sign in, the same for every installation, with nothing public; less code than before.

**Non-Goals:** see the proposal.

## Decisions

### D-1. The return address

`DUQ_CONNECTORS_SIGNIN_REDIRECT`, default `http://127.0.0.1:8081/oauth/callback`, is the `redirect_uri`. Nothing
listens there. The core refuses to start when it is not an `http` address of `127.0.0.1` or `localhost`. The
handler is configured for dynamic registration only, with `client_name` `Duq`; the kept sign-in (`oauth/<name>`) is
unchanged in form.

### D-2. The question

Where a sign-in begins, `Manager` asks the owner through `ask` (the function of `key-by-reply`):

```
<title> asks for a sign-in. Open: <URL>
After you allow the access, the browser shows a page that does not open. That is expected: copy the address of
that page and answer this message with it.
```

and keeps the returned message identifier in the sign-in. The text the caller — the model, or the command —
receives is `<title> asks for a sign-in. Duq sent the owner the link; the owner answers Duq's message with the
address the browser ends at.`. A second request while the sign-in is under way returns the same text and asks
nothing.

### D-3. The answer

`Manager.Answer` of `key-by-reply` also finds a sign-in by its question. The agent hands the text of the owner's
answer to `SignIns.Return(ctx, question, text)`, appends nothing to the journal, and tells the owner the result.
`Return` parses the text as an address and acts on its query exactly as `ServeHTTP` did on a request's: `state`
must be the sign-in's, `error` is the service's refusal, `code` goes to the waiting fetcher. The texts:

- a text that is no address or has neither `code` nor `error`:
  `That is not the address of the page. Copy it whole from the browser's address bar and answer the message again.`
  — the sign-in stays under way;
- another `state`: `That address is of another sign-in. Ask Duq to connect the server again.`;
- `error=<e>`: `<title> did not sign in: the service refused: <e>`;
- a code: the text of the connection, as today.

`ServeHTTP`, `page`, the `callback` type, `ClientDocument`, `cmd/duq/public.go` and the installer's `public.go` are
deleted.

### D-4. The stack and the installer

`deploy/compose.yaml` loses the service `edge`, its volume, the profile `edge` and the core's public port;
`.env.example` loses the five variables; `config.profiles` no longer reads an address. A `.env` of an earlier
version that holds the removed variables is rewritten without them.

### D-5. Tests

Unit: the question, the three refusals, the finished connection, the removed variables. `test/compose`: no service
`edge` in any configuration. Production: the scenarios without `Pipeline:` on Notion.

## Risks / Trade-offs

- The owner sees a browser page that does not open → the question says so beforehand; the same is shipped by
  OpenClaw and Claude Code.
- The answer holds the authorization code in the chat → the code is good once, only with the verifier the core
  holds, and is spent by the time the owner reads the reply.
- A server that supports only Client ID Metadata Documents cannot be signed in to → named in the proposal.

## Migration Plan

Deploy; on production remove the web server's site and certificate of the former public address by hand. The kept
sign-ins (`oauth/<name>`) stay good: a renewal needs no return address.
