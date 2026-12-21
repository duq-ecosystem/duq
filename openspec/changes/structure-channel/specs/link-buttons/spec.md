## REMOVED Requirements

### Requirement: A link without hyperlinks is shown alone
**Reason**: its scenario `Pipeline: The plain link is one line` demands a test that compares a format with its copy;
the test is deleted (`dead-weight`).
**Migration**: the requirement `A terminal that keeps no escape sequence shows the link alone` keeps the text and
the scenario of a dumb terminal; the plain line is seen where the installer runs without a terminal.

## MODIFIED Requirements

### Requirement: A link is one hyperlink with a hint
On a terminal, every link the installer shows SHALL be drawn under `<prompt>:` as: the whole link on one logical line,
an OSC 8 hyperlink to the link and plain text a selection takes; the dim line
`Ctrl+click opens the link · right-click copies it`; then, where `owner-identity` draws one, the QR code. No button
SHALL be shown. The only such link is the pairing's: an engine's sign-in link is its CLI's own.

#### Scenario: Pipeline: The link is one hyperlink to the exact link under the prompt
- **GIVEN** the styled pairing on a terminal of 100 × 30
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the screen shows the prompt, the link and the hint on rows of their own in that order and no button, and the
  output holds one hyperlink, opened with `id=duq-link` and that exact link and closed, around exactly the link

#### Scenario: The owner opens and copies the pairing link by the link itself in GNOME Terminal
- **GIVEN** the install command run over SSH in GNOME Terminal, with no owner paired
- **WHEN** the owner Ctrl+clicks the link, then right-clicks the link, chooses `Copy Hyperlink Address` and pastes into
  the browser
- **THEN** Telegram opens the bot, the pasted text is the whole link, and the installer still waits with
  `Waiting for you in Telegram`

## ADDED Requirements

### Requirement: A terminal that keeps no escape sequence shows the link alone
Where the terminal keeps no escape sequence (`TERM=dumb`), the prompt and the link SHALL be shown alone, without the
hint. Without a terminal, `<prompt>: <link>` SHALL be one line with no escape sequence.

#### Scenario: Pipeline: A dumb terminal shows the link alone
- **GIVEN** the styled pairing with `TERM=dumb`
- **WHEN** the link is shown
- **THEN** the output is the prompt and the link, with no escape sequence, no hint and no QR code

### Requirement: link-buttons is built of these packages
`internal/install/screen` SHALL be the only package that writes a link to a terminal: its styled screen draws the
hyperlink and the hint, its plain screen prints the line. It imports the standard library, `internal/install` for the
port it implements, the Charm stack (`charm.land/...`, `github.com/charmbracelet/colorprofile`),
`github.com/boombuler/barcode` and `golang.org/x/term`; only `cmd/duq` imports it. The capability adds no package.

#### Scenario: Pipeline: The linter holds the imports of the screen that draws a link
- **WHEN** the linter runs
- **THEN** an import of the Charm stack outside `internal/install/screen`, and an import of `internal/install/screen`
  outside `cmd/duq`, fail it

### Requirement: The port Pairing of the installer
`internal/install` SHALL declare the port the pairing's terminal is behind:

```go
type Pairing interface {
	Link(ctx context.Context, prompt, link string) error
	Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error
}
```

`Link` writes the prompt and the link and returns the error of the write; it reads nothing and waits for nothing.
`Wait` shows `title` while `run` runs, then the line `run` returned, and returns `run`'s error.

#### Scenario: Pipeline: The link is on the screen before the wait begins
- **GIVEN** the styled pairing on a terminal
- **WHEN** `Link` has returned and `Wait` is called
- **THEN** the screen holds the link above the wait's line

### Requirement: What link-buttons stores
The capability SHALL store nothing: no table, no secret, no file. A link is drawn from the two strings `Link` is
given and is drawn again by every run.

#### Scenario: A second run of the pairing draws its link anew
- **GIVEN** the production installation with no owner, and a pairing interrupted with Ctrl-C at its wait
- **WHEN** the install command is run again
- **THEN** the screen shows a link under the same prompt, with the hint under it

### Requirement: The configuration of link-buttons
The capability SHALL have no variable of Duq. What the terminal keeps is read by `colorprofile.Detect` from the
output and from the environment the screen is given as a value (`TERM`, `NO_COLOR` and what else the library
reads), never from the machine's environment: no profile draws the prompt and the link alone, a profile without
colours keeps the hyperlink. Nothing refuses a value.

#### Scenario: Pipeline: The screen reads the terminal from the environment it is given
- **GIVEN** the styled pairing built with the environment `TERM=dumb` as a value
- **WHEN** the link is shown
- **THEN** the output holds no escape sequence

### Requirement: The libraries of link-buttons
`charm.land/lipgloss/v2` SHALL colour the link and the hint, and `github.com/charmbracelet/colorprofile` detect
what the terminal keeps. The OSC 8 sequence is written by hand in one function, around text already styled: the
library ends a hyperlink with BEL, and this spec requires ST and the parameter `id=duq-link`.

#### Scenario: Pipeline: The hyperlink of a link ends with ST
- **GIVEN** the styled pairing on a terminal
- **WHEN** the link is shown
- **THEN** each of its two OSC 8 sequences, the opening and the closing, ends with `ESC \`

### Requirement: The budget of link-buttons
The link SHALL take at most 25 lines of working code (no blank line, no comment) and 60 lines of tests of
`internal/install/screen`, counted inside that package's own budget, where tests as a whole are never more than the
working code.

#### Scenario: Pipeline: The link stays inside its lines of the screen
- **WHEN** a pull request changes how a link is drawn
- **THEN** the two counts its description states for the link, working code and tests, are not above 25 and 60
