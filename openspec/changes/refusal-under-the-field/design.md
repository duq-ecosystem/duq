## Context

The installer's terminal is drawn by `internal/install/screen` with `charm.land/huh/v2` (fields and menus), run by
`charm.land/bubbletea/v2`, the spinner of `charm.land/bubbles/v2` and the styles of `charm.land/lipgloss/v2`. Before
this change `Styled.Ask` ran a form per answer in a loop of its own for the channel's token, and the sign-in screen
ran a form, then a spinner step, then a cross and a new form.

What the library offers, read in its source (`charm.land/huh/v2` v2.0.3 in the module cache):

- `Input.Validate(func(string) error)`: called when the field is submitted and when it loses focus; the error is
  drawn by the group under the field in the theme's `ErrorMessage` style, and the field stays. It is synchronous:
  it runs on the event loop, so a check that talks to a provider inside it would freeze the screen.
- A `huh.Form` is a Bubble Tea model (`Init`, `Update`, `View`); its README, "What about Bubble Tea?", shows it
  embedded in a model of the caller's. `Form.SubmitCmd` and `Form.CancelCmd` say what follows the end of the form.
- `Form.WithShowHelp`, `Form.WithKeyMap`, `Form.WithTheme`; `huh.NewDefaultKeyMap`.
- `spinner.Model` of `charm.land/bubbles/v2`, already the spinner of the steps.

What is held as good practice, and where it is stated:

- Command Line Interface Guidelines, https://clig.dev: show progress when something takes long, and print something
  within 100 ms; prompt only on a terminal; no animation and no colour off a terminal, with `NO_COLOR` and
  `TERM=dumb`; rewrite errors for people; use symbols where they make a line clearer.
- Nielsen Norman Group, "10 Design Guidelines for Reporting Errors in Forms",
  https://www.nngroup.com/articles/errors-forms-design-guidelines/: the message beside or under the field it is
  about; colour together with a mark, never colour alone; validate when the input is complete, not while it is
  typed; keep what the person typed so that it is corrected, not typed again; show success.
- Baymard Institute, "Usability Testing of Inline Form Validation",
  https://baymard.com/blog/inline-form-validation: remove the message as soon as the input is being corrected.
- The README of huh, https://github.com/charmbracelet/huh: validation of a field, its error under it, the key help.

## Decisions

- **D-1 One model draws every question.** `field` of `internal/install/screen/styled.go` is a Bubble Tea model
  that holds a one-field `huh.Form` and the steps' spinner. `Styled.Choose` and `Styled.Ask` both run it; nothing
  else draws a question. The form ends the program by `SubmitCmd = tea.Quit` and `CancelCmd = tea.Interrupt`.
- **D-2 The check runs off the event loop; the library shows its outcome.** On the submit key of a field with a
  check, `field` remembers the key, hides the key help (`WithShowHelp(false)`), starts the check in a goroutine
  with the answer without the spaces around it, and returns two commands: the spinner's tick and the read of the
  check's result from a channel of one. While it runs, every key and paste but the quit key is dropped, and `View`
  adds the spinner beside `Checking the answer` under the form. When the result arrives, `field` keeps it, shows
  the help again and gives the remembered submit key to the form; the field's `Validate` returns the kept problem,
  so huh draws the refusal under the field and stays, or accepts and ends. Any later key forgets the outcome, and
  huh removes the message on the next submit. No loop is written: an answer is asked again by the form itself.
- **D-3 Ctrl-C during a check.** The quit key reaches the form, which cancels; the context of the check is
  cancelled, and `Ask` waits for the goroutine (`sync.WaitGroup`) before it returns `install.ErrInterrupted`. No
  time limit of its own: the check is bounded by its caller's, the engine's time limit.
- **D-4 The accepted mark.** After the program ends with an accepted answer the screen writes one line through the
  writer of its steps, `mark(true, <accepted>)`: `<question>: <option>` for a menu, `Question.Accepted` for a
  field. `install.Question` gains `Accepted`; the installer gives the channel credential's title.
- **D-5 The sign-in screen is one type over the installer's screen.** `screen.ForSignIn` returns `signIn`, which
  holds the styled or the plain screen: `Ask` builds an `install.Question` (`Title` the question, `Prompt`
  `<question>: `, `Accepted` `Signed in`) and a check that refuses an empty answer with `The answer is empty.`
  before the caller's; `Check` is the screen's wait beside `Checking the answer`; `Steps` forwards.
- **D-6 The plain rule.** `Plain.Ask` is the one loop of the plain screen: print the prompt, read a line, ask the
  check; a problem is printed as a line and the prompt again; an accepted answer prints nothing. `Plain.Choose`
  prints the options and calls `Ask` with a check of the number. No spinner and no mark off a terminal.
- **D-7 The port.** `adapter.Dialogue.Ask(ctx, question, check func(ctx, answer) (refusal string, err error)) error`.
  `adapter.Secret.Login` calls it once: the form's error and a `RefusalError` of the check are the refusal's text;
  any other error ends the question; an accepted secret is kept inside the check. `enginetest.Dialogue` answers
  from a list and records the refusals; when its answers run out it returns `ErrNoAnswer`. The Claude adapter
  builds an engine for each check, since a step's process is closed after it.
- **D-8 The use case.** `provision.SignIn(ctx, screen, adapter, cfg, owner)` shows the adapter's steps, runs its
  `RuntimeSignIn` when it has one, and calls its `Login` once. `provision.Screen` is `adapter.Dialogue` and `Steps`.
  `cmd/duq/login.go` builds the values and calls it, so `cmd/duq` holds no use case.

## Risks

- A refused answer stays in the field. For a long token the owner clears it with the field's own keys before the
  next paste. This is the library's behaviour and the practice cited; the two-row paste of `claude-token-paste`
  now completes in the same field.
- The outcome of a check is passed to the library by giving it the submit key again. It depends on huh validating
  on submit, which is its documented contract (`Validate`).
