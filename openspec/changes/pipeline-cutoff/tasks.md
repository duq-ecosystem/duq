## 1. Immediate cutoff and fail-fast pipeline (`duq`)

- [x] 1.1 Reorder `Dockerfile` layers so immutable Python/venv layers precede commit-stamped Go binaries and separate `voice/src` from `/opt/duq-voice/.venv` (D-3)
- [x] 1.2 Exclude non-code `openspec/**`, `docs/**`, `**/*.md`, and `**/*.jsonl` in `sonar-project.properties` and use the runner's Java 21 without JRE provisioning in `Analysis` (D-3)
- [x] 1.3 Add per-job `run_started_at` background process-tree watchdog and `if: always()` deadline verification across every job in `.github/workflows/ci.yaml`, positive remaining-time guard on `Deploy`, registry inline cache on `Publish`, cache pruning in `compile`, matrix fail-fast in `tests`, sibling job fail-fast + completion check in `analysis` before uploading `checked`, and `conclusion == "success"` verification in `checked` (D-1, D-2, D-3)
- [x] 1.4 Validate with `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`, merge via PR and merge queue with CI green under two minutes, and verify `master` deployment under two minutes on production
