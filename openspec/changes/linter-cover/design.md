## Decisions

- **D-1** One strict rule per package named in the proposal, each allowing exactly what `go list -deps` shows it
  imports today. A final rule matches every file of `internal/**` and `cmd/**` that no earlier rule names and
  denies every package of this module, so a new package fails until it is given a rule; if depguard cannot express
  "not matched by another rule", the rule lists the known packages negated, and the design is amended to say so.
- **D-2** Each new rule is seen to refuse an import written on purpose, then the import is removed.
- **D-3** Order: last of the architecture changes, after `port-purity`, `install-app` and `node-tunnel`, so that it
  is written once against the final packages.
