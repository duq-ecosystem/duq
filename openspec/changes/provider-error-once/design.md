## Decisions

- **D-1 The decode of an error's body chooses the message and is no error of its own.** `do` in
  `internal/engine/native/wire.go` decodes the body of a response with an error status into `providerError`. A body
  that does not decode, or holds no message, gives the text of the status (`http.StatusText`); the error of the
  decode is not joined. The failure is the provider's status, which is told; why its body is not JSON is not Duq's
  to tell.

## Risks

A body cut by the network after an error status is told by the status alone.
