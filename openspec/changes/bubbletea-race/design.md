# Design

## The race

`Program.eventLoop` of `charm.land/bubbletea/v2` v2.4.1 answers the message of `RequestWindowSize` with
`go p.checkResize()` (`tea.go`). `checkResize` reads the size of the output terminal with
`term.GetSize(p.ttyOutput.Fd())` and sends a `WindowSizeMsg`. Every other goroutine of a run (the init command, the
resize listener, the command handler, the signal handler) closes a channel registered with `p.handlers.add`, and
`shutdown()` waits for every registered channel before it restores the terminal and `Run` returns. The goroutine of
`checkResize` is not registered, so nothing orders its read of the terminal before the return of `Run`.

`huh` sends `RequestWindowSize` from `Form.Init`. `TestCtrlCInAQuestionInterrupts` presses Ctrl-C at once; when the
form quits before that goroutine has read the terminal, the test's cleanup closes the pseudo-terminal while
`os.(*File).Fd` still runs on it, and the race detector reports it.

## Mechanism

The patch in the fork, in the `windowSizeMsg` case of `eventLoop`:

```go
ch := make(chan struct{})
p.handlers.add(ch)
go func() {
	defer close(ch)
	p.checkResize()
}()
```

`shutdown()` cancels the program's context before it waits, and both blocking sends of `checkResize` (`p.Send` and the
send of an error) select on that context, so the wait ends.

The fork's regression test `TestRunWaitsForWindowSizeRequest` (`tty_linux_test.go`) runs a program on a
pseudo-terminal whose size lookup, once requested, is held until the program's context is cancelled by `Quit`, then
released; it asserts that `Run` returns only after the lookup finished. Under `-race` it fails before the patch with
the same report as duq's test, and passes after it.

## Dependency

Go modules' `replace` directive (https://go.dev/ref/mod#go-mod-file-replace) maps `charm.land/bubbletea/v2` to the
module `github.com/duq-ecosystem/bubbletea/v2` at the pseudo-version of the fork's commit. The fork's `go.mod` keeps
the module path `charm.land/bubbletea/v2`, which a replacement may declare. The module proxy and the checksum database
serve the pseudo-version like any public module, so the pipeline needs no `GOPRIVATE`, `GONOSUMDB` or `GOPROXY`
setting. The change of `go.mod` and `go.sum` changes the inputs of the CI environment image, which the branch's
workflow `environment` rebuilds.
