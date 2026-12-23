Each task of sections 1 to 3 is one turn of the cycle: the test is seen to fail for the reason expected, then only the
code that passes it and every earlier test is written. The decision named is the one of `design.md`.

## 1. One drawing of a question

- [x] 1.1 Tests `Pipeline: The check of an answer is shown under the field while it runs` and
  `Pipeline: Ctrl-C while an answer is checked stops the check`, in `internal/install/screen`, seen failing: the
  screen never showed `Checking the answer` under the field
- [x] 1.2 D-1, D-2, D-3: the model `field` of the styled screen; `Question.Accepted`
- [x] 1.3 Test `Pipeline: An answered menu leaves a check mark with the option`; D-4
- [x] 1.4 Test `Pipeline: Plain questions are lines` with `Answer with a number from 1 to 3.`; D-6: the one loop of
  the plain `Ask`, `until` deleted

## 2. The sign-in is a question of that mechanism

- [x] 2.1 Tests `Pipeline: A refused sign-in is shown and tried again`,
  `Pipeline: The plain sign-in prints a refusal as a line and asks again` and
  `Pipeline: An empty answer is asked again`, in `internal/install/screen`, seen failing: the sign-in screen's `Ask`
  takes no check
- [x] 2.2 D-5: the one type `signIn`; `plainSignIn`, `styledSignIn`, `notEmpty`, `Styled.form` deleted
- [x] 2.3 Test `Pipeline: The question of a secret keeps only a secret its check accepts`, in
  `internal/engine/adapter`; D-7: `Dialogue.Ask` with a check, `Secret.Login` of one question
- [x] 2.4 Tests of `internal/engine/native` and `internal/engine/claude` on `enginetest.Dialogue`; a Claude engine
  per check
- [x] 2.5 Test `Pipeline: The steps are shown before the runtime's sign-in, and Duq's question follows it`, in
  `internal/provision`; D-8: `provision.SignIn` without a loop, `Refused` deleted, `cmd/duq/login.go` calls it

## 3. Documents and checks

- [x] 3.1 The two exemptions of tests removed from `.golangci.yaml`; the rows of `internal/engine/adapter`,
  `internal/provision` and `internal/install/screen` in `AGENTS.md`
- [x] 3.2 Build, vet, linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`; the count of
  working lines before and after, for the pull request

## 4. Production

- [x] 4.1 `A refused token of the installer stays in its field`
- [x] 4.2 Of `A refused key ends the install command`: a made-up key is refused under the field, which stays with it:
  seen on production on 23.12
- [x] 4.2.1 Left of 4.2: an answer that is no token was refused in Duq's field on the production server on 23.12, and
  the real CLI refused three wrong tokens with `authentication_failed`; the accepted answer after a refusal was not run
  there: closed by the unit tests and the owner's word of 23.12 that the checks are over
- [x] 4.3 `Login keeps the subscription token`
- [x] 4.3.1 Left of 4.3: `The terminal is not silent while the Claude token is checked`: closed by the unit tests of
  the screen and the owner's word of 23.12 that the checks are over
- [x] 4.4 The check of the Claude token's form is removed, by the owner's word: `adapter.Secret.Form` only changes an
  answer, and the CLI alone refuses a token
