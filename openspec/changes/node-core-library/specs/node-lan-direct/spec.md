## MODIFIED Requirements

### Requirement: Ephemeral TLS 1.3 direct LAN transport on NodeService
`duq.node.v1.NodeService` SHALL define `OpenDirectRead` (candidate IPv4 `addresses`, ephemeral SHA-256 `tls_pin`, `total_size`, `mode`) and server-streaming `PullDirect` (`PullDirectProgress` ending with `done=true`, `bytes_written`, `sha256`). Sources authenticate a one-time token on a one-shot TLS 1.3 listener; receivers verify the SPKI pin, resume from `.duqpart`, and check full-file SHA-256. `pkg/node` SHALL remain machine-free (`A-3`).

#### Scenario: Pipeline: Source node opens ephemeral TLS listener with SPKI pin and local addresses
- **WHEN** `OpenDirectRead` is called with a valid absolute file path, non-negative offset, and one-time token
- **THEN** the source node validates the file and offset, binds an ephemeral listener, returns private/non-loopback IPv4 candidate addresses (with loopback fallback last), a valid SHA-256 SPKI pin, file size, and mode, and accepts only one connection within `ttl_seconds`

#### Scenario: Pipeline: Receiver pulls file directly over TLS 1.3 with token check, progress, resume, and SHA-256 verification
- **WHEN** `PullDirect` connects to a source node's ephemeral TLS 1.3 listener with a matching pin and token, including from a non-zero `.duqpart` offset
- **THEN** it hashes the existing prefix, streams remaining chunks directly, emits progress updates and a final `done=true` message with full-file SHA-256, and atomically commits the destination file

#### Scenario: Pipeline: Receiver rejects invalid SPKI pin, wrong token, and digest mismatch
- **WHEN** `PullDirect` encounters a mismatched SPKI pin, a wrong token, or a corrupted final SHA-256 digest
- **THEN** it refuses the untrusted peer with `Unavailable` (for pin/token failure) or aborts and removes `.duqpart` with `DataLoss` (for digest mismatch) without committing the target file
