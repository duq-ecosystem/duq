## MODIFIED Requirements

### Requirement: The variables the installer reads and the flags of its commands

The installer SHALL read, and never decide: `DUQ_IMAGE` (a reference that ends in `:<tag>`, whose tag `duq deploy`
replaces by the commit), `DUQ_NODE_NAME`, `DUQ_HTTP_PORT` and `DUQ_PUBLIC_PORT` (ports on `127.0.0.1`). `duq install`
SHALL refuse a `--dir` that is absent or not absolute. `install.sh` SHALL default `DUQ_DIR` to `/opt/duq` and
`DUQ_IMAGE` to `ghcr.io/duq-ecosystem/duq:latest`, the value `.env.example` holds too.

#### Scenario: Pipeline: An install directory that is not absolute is refused
- **WHEN** `duq install` runs without `--dir`, and with `--dir opt/duq`
- **THEN** each exits with a non-zero status, the first with `duq: --dir is required` and the second with
  `duq: --dir must be an absolute path: opt/duq`

#### Scenario: Pipeline: no reachable vulnerability
- **WHEN** the pipeline runs `govulncheck ./...`
- **THEN** it exits with code 0
