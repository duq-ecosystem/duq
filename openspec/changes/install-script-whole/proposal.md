## Why

The scenario `A partly downloaded install script does nothing` failed on its verification for production.
`scripts/install.sh` was one function called on its last line, `main "$@"`. Piped into `sh` and cut inside that line
after `main` or `main `, the script runs the whole installation under dash and under busybox ash: the beginning of
the last line is itself a complete command, the call of the function without its arguments. A function called on
the last line does not make a cut script do nothing; it moves the danger to the bytes of that line.

## What Changes

- `scripts/install.sh` is one brace group, `{` after the comments and `}` on its last line, which holds the whole
  body: `set -eu` and every command. The function and its call go. The commands, their order and the interface of
  the script are unchanged: the install command of `README.md`, `DUQ_IMAGE`, `DUQ_DIR` and the variables it passes
  to `duq install`.
- The requirement `The package deploy and the install script` of `install` says what makes a cut script do nothing:
  the closing brace on the last line, and no function.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `install`: the form of `scripts/install.sh`.

## Requirements of open changes this change builds on

`pipeline-trust`, in flight on `master`, modifies `The package deploy and the install script` (the program is copied
beside its place and renamed over it; no `--dir`), and the code of `master` is that text. This change modifies the
requirement from the text of `pipeline-trust`, and is archived after it.

## Impact

Code: `scripts/install.sh` only. Tests: none in the repository; `AGENTS.md` forbids a test that reads the text of
`scripts/install.sh`, and what it does is verified on the production installation.

Stored: nothing. No table, no file, no variable is added or changed.

Dependencies: none added, none removed.

Deliberately absent:

- No function in the script, and no check of a marker or of the script's length: a brace group is parsed whole by
  the shell before any of it runs (POSIX, Shell Command Language, 2.9.4 Compound Commands), which is the whole
  mechanism.
- No change of `README.md`: the install command and its variables stay as they are.
