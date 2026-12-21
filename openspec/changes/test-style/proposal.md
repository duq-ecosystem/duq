## Why

A review of the tests against the Go project's test comments and the Google and Uber guides, checked again by
count, found: about twenty hand-written assertion helpers with about 140 calls; `t.Fatalf` on comparisons that are
independent of what follows (521 against 321 `t.Errorf`); two tests that panic instead of failing; failure messages
without the function or the wanted value; errors compared by their exact text where the code has a named error.

## What Changes

- A test compares in its own body and says what it got and what it wanted; the assertion helpers are gone. A helper
  that builds or sets up stays and calls `t.Helper()`.
- A comparison whose failure does not make the rest of the test meaningless reports with `t.Errorf`; `t.Fatalf`
  stays where the test cannot go on.
- No test panics: a failed precondition fails the test.
- A failure message names the function called, what it returned and what was wanted.
- An error is compared with `errors.Is` or `errors.As` where the code names it; an exact text is compared only where
  the text itself is the requirement (a sentence the owner reads).
- A table's rows name their fields; a table does not branch on a row's name; a subtest's name has no space or slash.
- No test's subject, scenario or coverage changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-pyramid`: a test's failure tells what was called, what came and what was wanted.

## Impact

Code: `*_test.go` and the `<port>test` packages only. Stored: nothing. Dependencies: none. Absent on purpose:
`github.com/google/go-cmp` in place of `reflect.DeepEqual` (97 places), a new dependency the owner has not been
asked about; the exact comparison of serialized JSON where the JSON is what Duq sends to a system outside.
