The script has no unit test: `AGENTS.md` forbids a test that reads the text of `scripts/install.sh`. Its property is
checked once by hand (`design.md`, Verification) and on the production installation.

## 1. The script

- [x] 1.1 D-1: `scripts/install.sh` is one brace group closed on its last line; the function and its call go; the
  comment of its head says why
- [x] 1.2 The check of `design.md`, Verification, under dash and busybox ash: no call for any cut before the closing
  `}`, and the whole script makes the calls it made before, in the same order

## 2. Checks

- [x] 2.1 `sh -n` and `shellcheck` of the script, build, linter, `go test -short -race -count=1 ./...`,
  `openspec validate --all --strict`

## 3. Production and the archive

- [ ] 3.1 Verify on the production installation: `A partly downloaded install script does nothing`, for every cut
  inside the last line, and `The install command run again replaces the program whole`
- [ ] 3.2 Archive the change after `pipeline-trust`: `openspec-archive-change`
