## Decisions

- **D-1** `TestCtrlCAtTheDatabaseStepOfTheInstallerEndsIt`, `TestCtrlCAtTheTokenFieldEndsTheInstaller`,
  `TestInterruptAtAQuestionEndsTheInstaller`, `TestThePipedAnswerAfterTheStatusesReachesItsQuestion` and
  `TestTheRealComposeKeepsTheContainersOfTheProjectThatWasNotEntered` call `t.Parallel()` first. Each already takes
  `uniqueProject`, `freePort` and `t.TempDir()`, as the three parallel tests of the package do.
- **D-2** In `copy_test.go` the handler of `/containers/create` writes the daemon's status and body to the client
  when the status is not 201, and goes on as before for a created container.
