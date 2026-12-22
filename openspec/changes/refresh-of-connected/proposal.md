## Why

Two defects of `/connectors refresh` and `connectors_refresh` have one origin (the audit of 22.12, F170 and F171).

- A refresh took any kept connector. One that waits for a key or a sign-in, whose server lists its tools to anybody,
  had its tools kept and was marked connected: the tools were offered to the model while `/connectors` said
  `waits for a key`. The requirement in force is `external-connectors`, "Duq lists, refreshes and removes what is
  connected": a refresh is of a connected server.
- A refresh dropped the names of the tools it left out. A tool whose description grew past
  `DUQ_CONNECTORS_TEXT_LIMIT` was told as `gone`, and the owner looked for the fault at the server. The requirement
  in force is `connector-hardening`, "What a server sends is bounded": Duq leaves such a tool out, "naming what it
  left out".

The origin: `Refresh` was a second, thinner copy of the tail of a connection (the definitions, `choose`,
`ReplaceTools` of `merged`), which lost `Left out:`; and what a connector waits for was decided in `List` alone, so
`Refresh` had no rule to read.

## What Changes

- The tools of a server's definitions are kept by one function, `keepTools`, which returns the tools chosen, what is
  new, changed and gone, and what was left out. A connection and a refresh both end in it; the copy in `Refresh` is
  deleted, and the line `Left out:` is written by one function, `leftOut`.
- What a connector waits for is one function, `pending`, read by `List` and by `Refresh`.
- A refresh of a kept connector that is not connected answers `<title> is not refreshed: <what it waits for>.`, with
  the words of `/connectors` (`waits for a key`, `waits for a sign-in`, `not connected`), and asks its server
  nothing (the tech lead's ruling of 22.12 on F170).
- The text of a refresh that left tools out ends with the line `Left out: <names>`, as the text of a connection
  does.
- The comment of `Dependencies.SignIns` says what the type holds (F27). `/key` with a key of several words or with
  a line break has a test: it is a form the command does not know, answered with the usage (F83).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: what a refresh of a connector that is not connected answers, and the line `Left out:` of a
  refresh.

## Requirements of open changes this change builds on

None: no open change holds a delta of `Duq lists, refreshes and removes what is connected`.

## Impact

Code: `internal/connectors/manager` (`manager.go`: `keepTools`, `leftOut`, `pending`, `connected`, `Refresh`,
`List`).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No sign-in begun by a refresh, and no key asked by it: a refresh reads nothing of a server that is not connected.
- No new word for a tool that is kept no more because it was left out: it is `gone`, and `Left out:` names why.
- No change of the bound of the tools read of a server (F36).
