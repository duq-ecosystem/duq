## Context

`scripts/install.sh` on `master` (1293 bytes) defines `main() { … }` and ends with the line `main "$@"`, which
starts at byte 1283. The install command of `README.md` pipes the script into `sh`, which reads and runs it command
by command. Cut at byte 1287 (`main`) or 1288 (`main `), the input ends in a complete simple command: `sh` calls the
function with no arguments, and the installation runs whole (`docker pull`, `mkdir`, `docker create`, `docker cp`,
`docker rm`, `mv`, `exec duq install`). This was seen under dash and under busybox ash; every other cut before the
last byte does nothing. The cause is the form of the script: its last command can be cut into a shorter command
that is still complete.

## Structure

No package, port, table, secret, variable or library is added. One file changes, `scripts/install.sh`: the
comment of its head says it is one brace group; `{` opens the group after the comments, the body of the function is
its body, `set -eu` its first command, and `}` its last line. `main() {` and `main "$@"` go. Read: POSIX.1-2024,
Shell Command Language, 2.9.4 Compound Commands (grouping command) and 2.10 Shell Grammar, where a `brace_group` is
`Lbrace compound_list Rbrace`: the shell has read the closing `}` before it runs the group.

## Decisions

- **D-1 The script is one brace group closed on its last line.** A prefix of the script that ends before the closing
  `}` holds an unterminated group, which `sh` refuses as a syntax error at the end of its input, having run
  nothing; the comments before the group run nothing. The group's last line is the single byte `}` and its newline:
  there is no shorter complete command inside it.

  *Rejected:* a function whose call is the last line, the form that failed. *Rejected:* a subshell `( … )`: it is
  parsed whole too, but `exit` and `exec` would end a child of `sh`, not `sh`, and `set -eu` would hold in the child
  only; the brace group runs in `sh` itself, as the function did.

## Verification

Once, by hand, outside the repository: for every length `n` from 0 to the script's length less one,
`head -c n scripts/install.sh` piped into dash and into busybox ash, with a `PATH` of stubs that record each call of
`docker`, `mkdir`, `mv`, `rm` and `id`; then the whole script, whose recorded calls are those of the script before
this change, in the same order. On production: the scenario `A partly downloaded install script does nothing`.

## Risks

- The cut that ends after the closing `}`, before its newline, is the whole script; `sh` runs it, as it runs the
  whole script.
