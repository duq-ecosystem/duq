## Decisions

- **D-1** `telegram.go`: the branch of `m.Text == ""` and the constant `onlyText` are gone; the message is handed
  to `accept` as any other.
- **D-2** `intake.go`: after the stranger's branch and before the commands, an owner's message whose text is empty
  is answered by `ch.Send` with the constant `onlyText`, declared beside `stranger`; a failed send fails the
  handing over, as the stranger's reply does, so the update stays unconfirmed. The existing scenario
  `Unsent fixed reply leaves the update unconfirmed` keeps its test, moved to the intake where its subject now is.
