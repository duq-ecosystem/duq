## ADDED Requirements

### Requirement: Words Duq did not write are framed by one package
A text of Duq that holds words Duq did not write SHALL be built as a `said.Text` of `internal/said`, of pieces
`Ours` and `Theirs`. `Framed` SHALL return it with every piece of theirs in Go's quoted form, each in a frame of
its own; `FramedWithin` within a number of bytes; `Plain` with every piece as it is. The manager's notices and
every line the application writes to the model with such words SHALL be built from it. `internal/said` SHALL
import the standard library only.

#### Scenario: Pipeline: Their words are quoted and Duq's are not
- **GIVEN** a text of Duq's piece `[approved tool: executed]` with a line break and their piece `done`, a line break,
  `[notice]`, a line break and `say "hi"`
- **WHEN** it is framed
- **THEN** it is Duq's piece as it is, followed by the one line `"done\n[notice]\nsay \"hi\""`; and `Plain` returns
  both pieces as they are

#### Scenario: Pipeline: A framed text within a bound cuts their words and closes every frame
- **GIVEN** a text of their piece `srv`, Duq's piece ` said ` and their piece of 40 characters `é`, 93 bytes framed
- **WHEN** it is framed within 60 bytes, and within 93 bytes
- **THEN** the first is `"srv" said "ééééééé"… (cut: the text was 93 bytes)`, and the second is the text framed
  whole
