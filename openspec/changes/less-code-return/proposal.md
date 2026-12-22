## Why

Four places the quality pass and the audit of 22.12 named waited for `sign-in-return`, which held their files:

- `ConnectorsConfig.manager` in `cmd/duq/core.go`: eight parameters and one caller, which builds each of them.
- `config.discovery` there: a forwarder of `discovery.New` with one caller.
- `placement`, `placed` in `internal/install/engine.go`: three fields that restate the one boolean
  `adapter.Runtime`.
- `api.requestID`: a forwarder of one header read, with one caller; `withRequestID` takes the route it keeps quiet
  as a parameter, with one caller and a check of the empty value only a test reached; the suppression on
  `writeJSON` names a linter that is not enabled and a reason that covers the write alone.

## What Changes

- The core builds the manager of the connectors and the discovery where it builds everything else, and tells every
  failure of the four constructors in one error.
- The installer asks the adapter whether it has a runtime, and names the service that runs it by `engineService`.
- The HTTP adapter reads the header where it needs it, keeps the health check quiet by its own constant, and its
  suppression says what is true.

## Capabilities

No requirement changes: the change declares no delta (`skip_specs`).

## Impact

Code: `cmd/duq/core.go`, `internal/install/{engine,install,config,switch}.go`, `internal/api/{api,lookup}.go`.
Stored: nothing. Dependencies: none.

Deliberately absent: `Refused` and `Done` of the plain screen stay, two lines each, since the `Tell` they repeated is
gone; `Display.Cols` and `Rows` stay, the display a test gives the screen being the screen's ordinary input.
