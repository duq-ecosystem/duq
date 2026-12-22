## Decisions

- **D-1 A receive that does not wait.** `created` is a channel of one place. The proxy sends the identifier before
  it interrupts the copy, and `CopyProgram` returns only after that interruption or after a failure of its own. So
  when `CopyProgram` has returned, the identifier is in the channel or no send will come: the test receives with a
  `select` whose `default` is `t.Fatalf` with the copy's error.

- **D-2 The daemon's refusal is told.** The proxy's handler fails the test with the status of the daemon's answer
  when the answer holds no container.

`closedPort` of `test/integration/programs_test.go` stays: a port just closed is how a test names an address
nothing listens on, and no run has failed by it.
