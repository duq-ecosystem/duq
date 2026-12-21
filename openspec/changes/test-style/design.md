## Decisions

- **D-1** The places are those of `reviews-2026-12-21/verify-go-rules.md` T1–T9 of the process repository, each
  fixed where the present tests still have it; the executor lists what it found beyond them.
- **D-2** `t.Fatalf` becomes `t.Errorf` only where the following lines do not use what failed (a nil value, an
  index, an error that makes the result meaningless stay fatal).
- **D-3** A contract suite of a `<port>test` package keeps failing the test it is given; its messages gain the
  method called and the wanted value.
- **D-4** One package per commit, each with the unit tests of that package green before and after; no test is
  deleted, and no non-test file changes. The number of test functions and of subtests before and after is reported
  and is equal.
- **D-5** Every `//nolint` of a test file states the reason that holds for that line; one whose reason is another
  line's or no longer holds is removed with what it excused.
