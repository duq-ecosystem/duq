## Decisions

- **D-1** `TestCtrlCAtTheDatabaseStepOfTheInstallerEndsIt`, `TestCtrlCAtTheTokenFieldEndsTheInstaller`,
  `TestInterruptAtAQuestionEndsTheInstaller`, `TestThePipedAnswerAfterTheStatusesReachesItsQuestion` and
  `TestTheRealComposeKeepsTheContainersOfTheProjectThatWasNotEntered` call `t.Parallel()` first. Each already takes
  `uniqueProject`, `freePort` and `t.TempDir()`, as the three parallel tests of the package do.
