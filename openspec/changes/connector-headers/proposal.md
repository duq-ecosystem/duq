## Why

Two defects of `external-connectors`, found after it was archived.

A server of the registry may declare a required header without marking it secret: `Authorization` with the value
`Bearer {api_key}`, or a constant such as `Accept`. Duq asks the owner only for a header marked secret and sends the
server only what the owner gave, so such a server is called without the header and the connection ends with
`asks for a sign-in Duq cannot do yet` or fails. The registry holds fourteen such headers.

The spec says a server that fails is told as `<title> did not connect: boom`; the text the owner gets names the
method as well: `<title> did not connect: calling "tools/list": boom`. The spec and the code disagree.

## What Changes

- A required header whose declared value is empty or holds a placeholder is asked from the owner by `/key`, marked
  secret or not, and its value is kept in the store of secrets.
- A required header declared with a constant value is sent to the server as declared, at the connection and at every
  call.
- The search marks a server `(needs a key)` by the same rule.
- The text of a header "with no place for the key" goes away: such a header is a constant and is sent.
- The scenario of a failing server states the text the owner gets.

## What is stored

Nothing new. A value the owner gives is kept under `connector/<name>` in the store of secrets, as today; a constant
is read from the declaration kept in the table `connectors`.

## What is deliberately absent

- Headers that are not required: they are neither asked nor sent.
- The fields `default`, `choices` and `variables` of a header of the registry.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: which headers the owner is asked for, which are sent, and the text of a server that fails.

## Impact

- `internal/connectors` (`manager.go`, `provider.go` and their tests).
