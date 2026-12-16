# Recorded exchanges with the Claude Code CLI

`recorded.jsonl` holds what `claude` 2.1.335 wrote to its standard output on 2026-12-16 in four runs, one object per
line with the name of the run. Paths and request identifiers are replaced; nothing else is changed. Every run had the
arguments

```
-p --input-format stream-json --output-format stream-json --verbose --model haiku
--system-prompt "Answer in one short sentence." --tools "" --setting-sources "" --strict-mcp-config
--disable-slash-commands
```

and `--session-id <uuid>` (a new session) or `--resume <uuid>`, and read one line from its standard input, which was
then closed:

```
{"type":"user","message":{"role":"user","content":"Say the word one."},"parent_tool_use_id":null}
```

Exit statuses: 0 for the two answered runs, 1 for the unknown session and for the signed-out runtime.

A fifth run, not recorded, kept one process and gave it two lines in a row: each got its own `system`, `assistant` and
`result` lines, the process waited between them and exited with 0 when its input was closed.
