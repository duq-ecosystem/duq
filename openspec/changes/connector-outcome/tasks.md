Implemented on `master` after `core-survives` and `connector-faults` are merged. Each task is scenarios of the
delta: the test first, seen to fail for the reason expected, then only the code that makes it and every earlier
test pass. The decision named is the one of `design.md`; the lines are working Go, added and removed.

## 1. The notice in the agent

- [x] 1.1 `Pipeline: A notice is appended as an input of the owner in the default channel`,
  `Pipeline: Two notices of one text are two inputs`; D-1, D-2: `Notify` in `notice.go`, `kindNotice`,
  `noticeOrigin`, the kind accepted by `received` (+11 −0)
- [x] 1.2 `Pipeline: The context holds a notice under its mark`; D-4: `noticeMark`, its line in `messageSeen`, the
  kind in `start` (+5 −0)
- [x] 1.3 `Pipeline: The system text names the notice's mark`; D-4: the text in `system.md`, the fourth argument of
  `system()` (+0 −0)
- [x] 1.4 `Pipeline: The model's answer to a notice is what the owner receives`,
  `Pipeline: A notice leaves a pending approval pending`, `Pipeline: A notice whose model call fails is a failed
  turn`, `Pipeline: A notice appended before a stop is answered once after the start`; D-3: the kind in the
  `switch` of `step` (+0 −0)
- [x] 1.5 `Pipeline: A text told before the start is refused`, `Pipeline: A notice the journal refuses is the error
  of Notify`; D-5: `Tell`, `tell.go` and `tell_test.go` deleted, `send` moved into `command.go` (+0 −9)

## 2. The end of a sign-in in the connectors

- [x] 2.1 `Pipeline: A token endpoint that names an error ends the sign-in as a refusal`; D-7:
  `connectors.RefusalError`, its use in `mcp.Client.SignIn`; the servers in memory end a sign-in with a given error
  (+13 −0)
- [x] 2.2 `Pipeline: A code of the callback that RFC 6749 does not name is given as it was sent`,
  `Pipeline: A refusal of the token endpoint is given with its code and description`,
  `Pipeline: A refusal without a description ends after its code`,
  `Pipeline: A line break in a description stays inside its quotes`,
  `Pipeline: An unknown error of the callback is not repeated`; D-7:
  `Refuse` with a description and one result, the type `refusal` deleted (+2 −7)
- [x] 2.3 `Pipeline: A sign-in nobody finished is told`, as the delta restates it; D-9 (+0 −0)
- [x] 2.4 `Pipeline: A description longer than the limit is cut and says so`; D-10 (+4 −0)
- [x] 2.5 `Pipeline: The end of a sign-in with a link is given as one notice and sent to nobody`,
  `Pipeline: The request that began a sign-in is answered with the link and nothing later`,
  `Pipeline: A sign-in that ends before its link gives no notice`, and the restated
  `Pipeline: The callback finishes the connection`, `Pipeline: A call of a server that signed Duq out gives a
  link`, `Pipeline: A store that fails at the end of a sign-in keeps the connector and its grant`,
  `Pipeline: A store that fails before a sign-in's link is the request's error`; D-6: `Dependencies.Notify`,
  `Manager.notify` (+0 −0)

- [x] 2.6 `Pipeline: The names of a signed-in server are quoted in the notice`,
  `Pipeline: A failure of the server is quoted in the notice`, `Pipeline: The notice of a success is bounded as a
  refusal is`, `Pipeline: A sign-in that ends as the core stops is still notified`, and the restated
  `Pipeline: A description longer than the limit is cut and says so`; D-6, D-7a, D-10: `said`, `framed`, `plain`,
  the notice in `context.WithoutCancel` (+40 −10)

## 3. The callback

- [x] 3.1 `Pipeline: The callback answers the browser as before`,
  `Pipeline: The callback gives the sign-ins the error and its description unchanged`,
  `Pipeline: A refusal of the service is told`; D-8: `callback`, the interface `SignIns` (+1 −9)

## 4. The composition root and the documents

- [x] 4.1 `cmd/duq/core.go`: `server.notify` in place of `server.tell`, given to the manager; D-6 (+0 −0)
- [x] 4.2 `AGENTS.md`: the row of `internal/agent` (`Notify` in place of `Tell`, `notice.go` in place of `tell.go`),
  of `internal/connectors` (`RefusalError`) and of `internal/api`

## 5. Checks

- [x] 5.1 Build, linter, unit tests, govulncheck, gitleaks, the image, `test/integration`, `test/compose`,
  `openspec validate --all --strict`; the count of working lines and of the linter's findings before and after,
  for the pull request

## 6. Production

- [ ] 6.1 Deploy, and verify on the production installation, in Telegram: `The owner signs in to a server from the
  chat`, `Duq tells its owner in its own words that a service refused the sign-in`,
  `Duq tells its owner that a link nobody used is no longer good`, `A tool of a signed-in server answers`,
  `The owner manages and uses the connected servers as before`, `An input is a fact of the journal with its kind`
