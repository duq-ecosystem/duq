## Why

The owner asked for no test of the deployment. `deploy/compose_test.go` and `deploy/embed_test.go` remain: ten tests
that parse `compose.yaml`, `.env.example` and `install.sh` and compare their text with a second copy of it written
in the test. They run nothing; what the files do is shown by `test/compose` on the real Docker Compose and by the
production installation.

## What Changes

- `deploy/compose_test.go` and `deploy/embed_test.go` are deleted, with the dependency only they used.
- The four scenarios those tests were the proof of are removed; their requirements keep every other scenario.
- `AGENTS.md` forbids a test of the text of the stack's files.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-pyramid`: the files of the stack have no test of their text.
- `engine-isolation`, `install`, `input-types`: the scenarios proved by reading a file's text are gone.

## Impact

Code: two test files deleted, `go.mod`, `AGENTS.md`. Stored: nothing. Dependencies: `go.yaml.in/yaml/v3` is no longer
required directly. Absent on purpose: any replacement test.
