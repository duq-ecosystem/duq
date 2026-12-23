Each task of sections 1 to 3 is one turn of the cycle: the test is seen to fail for the reason expected, then only the
code that passes it and every earlier test is written. The decision named is the one of `design.md`.

## 1. The question tells to paste

- [x] 1.1 Test `Pipeline: The token question keeps a token the CLI accepts`, in `internal/engine/claude`, seen failing:
  the adapter asked `Token the Claude CLI printed above`
- [x] 1.2 D-4: `tokenQuestion`; the question of the paste tests of `internal/install/screen` follows it

## 2. The steps are declared and shown before the runtime's sign-in

- [x] 2.1 D-1, D-5: the field `RuntimeSignInSteps` and the declarations of the Claude and the Antigravity adapters
- [x] 2.2 Test `Pipeline: The steps of a runtime's sign-in are shown before it runs`, in `cmd/duq`, seen failing:
  `duq login` left an empty standard output
- [x] 2.3 Tests `Pipeline: The styled screen shows the steps of a sign-in numbered under their heading`,
  `Pipeline: The plain screen prints the steps of a sign-in as lines` and
  `Pipeline: A sign-in without steps shows nothing`, in `internal/install/screen`, seen failing: the sign-in screen
  has no `Steps`
- [x] 2.4 D-2, D-3: `Steps` of the two sign-in screens, and `login` calls it before `RuntimeSignIn`

## 3. Documents and checks

- [x] 3.1 The rows of `internal/engine/adapter`, `internal/engine/claude` and `internal/install/screen` in
  `AGENTS.md`
- [x] 3.2 Build, vet, linter, `go test -short -race -count=1 ./...`, `openspec validate --all --strict`; the count of
  working lines before and after, for the pull request

## 4. Production

- [x] 4.1 `Login keeps the subscription token`, and `The owner signs the Claude engine in on the CLI's
  screen` but for the steps shown before that screen: the install command on the production server with the engine
  `claude` signed out
- [x] 4.1.1 Of 4.1: `The owner is told the steps of the Claude sign-in before the CLI's screen`: by the owner's word,
  who signed in with the install command on 23.12
- [x] 4.1.2 Left of 4.1: `A token copied as two rows is accepted`: closed by the unit tests and the owner's word of 23.12 that the checks are over
- [x] 4.2 `The owner is told the steps of the Antigravity sign-in before the CLI's screen`: seen on production on
  23.12; `The owner signs the Antigravity engine in on the CLI's screen`: by the owner's word, who signed in on
  production
- [x] 4.3 Archive the change: `openspec-archive-change`
