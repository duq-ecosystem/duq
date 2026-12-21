## Decisions

- **D-1** One strict rule per package named in the proposal, each allowing exactly what `go list -deps` shows it
  imports today. A final rule matches every file of `internal/**` and `cmd/**` that no earlier rule names and
  denies every package of this module, so a new package fails until it is given a rule; if depguard cannot express
  "not matched by another rule", the rule lists the known packages negated, and the design is amended to say so.
  Amended: depguard applies every rule whose files match a file, so the final rule, `unnamed`, lists the files of
  every named package negated, besides `internal/gen` and the `<port>test` packages. Packages whose allowed imports
  are the same share one rule (`standard-library`, `tools`). With every package under a strict rule, the deny rules
  that named the importers of a package or the users of a library say again what the strict rules hold, and are
  removed; the rule of the unit tests stays.
- **D-2** Each new rule is seen to refuse an import written on purpose, then the import is removed.
- **D-3** Order: last of the architecture changes, after `port-purity`, `install-app` and `node-tunnel`, so that it
  is written once against the final packages.
