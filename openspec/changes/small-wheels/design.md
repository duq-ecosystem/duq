## Decisions

- **D-1** `cmd/duq/engine.go`: `stop := context.AfterFunc(ctx, server.Stop); defer stop()` in place of the
  goroutine and its channel.
- **D-2** `claude/process.go`: `uuid.NewV4().String()` in place of `newSession`'s body; if the standard library's
  `uuid` is not in the toolchain the pipeline builds with, the executor stops and reports.
- **D-3** `internal/environment`: a type `Positive[T]` (or two concrete types, for a duration and an integer —
  whichever the configuration fields need) with `UnmarshalText` that refuses a value not above zero with the
  present words; the tag `positive` and `notPositive` are deleted. The message keeps the variable's name; if
  `caarlos0/env` does not put it there, the wrapper of the parse does, and the scenario's test shows the line.
- **D-4** `recorder.Unwrap() http.ResponseWriter`.
- **D-5** `styled.go` keeps its own `hyperlinkTo`, which writes the OSC 8 sequence ended by ST around the text
  already styled. `lipgloss.NewStyle().Hyperlink(url, "id=duq-link").Render(text)` of `charm.land/lipgloss/v2`
  v2.1.1 ends both sequences with BEL (`ansi.SetHyperlink` of `github.com/charmbracelet/x/ansi` v0.12.0 writes
  `\x1b]8;<params>;<uri>\x07`), and the requirement `The hyperlinks of a link are one link opened only by a click` of
  `link-buttons` demands ST: put in its place, the screen's link tests fail with the hyperlink unpaired. The plain
  screen is untouched.
- **D-6** `atomicfile.Write` calls `f.Sync()` before `Close` and the rename.
