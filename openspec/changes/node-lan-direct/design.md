# Design: node-lan-direct

## Coordination flow

`P-1` (`internal/nodes/link`) acts as the trusted coordinator over the existing pinned reverse tunnels:

1. `P-1` probes the destination's persisted `.duqpart` offset via `StatPartial`.
2. `P-1` generates a random 32-byte hex one-time token (`crypto/rand`) and calls `OpenDirectRead` on the source node with `path`, `offset`, `token`, and `ttl_seconds` (default 30).
3. The source node validates the file and offset, generates an ephemeral ECDSA P-256 certificate, binds an ephemeral TCPv4 listener on `:0`, starts a single-accept TLS 1.3 goroutine bounded by `ttl_seconds`, and returns candidate `ip:port` addresses (private/non-loopback IPv4 first, `127.0.0.1:port` last as same-host fallback), the base64 SHA-256 SPKI pin, `total_size`, and `mode`.
4. `P-1` calls `PullDirect` on the destination node with `addresses`, `tls_pin`, `token`, `dest_path`, `mode`, `overwrite`, `offset`, and `dial_timeout_ms` (default 1500).
5. The destination node dials candidate addresses in parallel (canceling losers on the first connected peer), verifies the TLS 1.3 SPKI pin with `subtle.ConstantTimeCompare`, sends the token, receives the framed stream, hashes `[0..offset)` for resume, writes to `.duqpart`, emits `PullDirectProgress` updates (~every 4 MiB or 500 ms), verifies full-file SHA-256, and commits atomically (pausing on mid-stream drops, aborting on digest mismatch).
6. If `OpenDirectRead` or `PullDirect` returns `codes.Unimplemented`, or `OpenDirectRead` returns `codes.Unavailable`, or `PullDirect` fails with `codes.Unavailable` before advancing any bytes, `P-1` immediately falls back to the existing VPS relay (`Via: "relay"`). If `PullDirect` advanced bytes before dropping, the retry loop resumes from the new `StatPartial` offset.

## Wire framing (over TLS 1.3)

- Client → Server: `uint16(len(token))` (big-endian) + UTF-8 token bytes.
- Server validates token in constant time (`subtle.ConstantTimeCompare`), closes the listener after accepting the single connection, and responds:
  - `uint8(status)`: `0x00` OK, `0x01` rejected/error.
  - On `0x00`: `uint64(total_size)` (big-endian).
  - Repeated frames: `uint32(chunk_len)` (big-endian, `<= 1 MiB`) + `chunk_len` raw bytes.
  - Trailer: `uint32(0)` + 32-byte raw SHA-256 digest of the complete file `[0..EOF]`.

## Architecture compliance (`A-3`)

- `internal/node` remains machine-free: `DirectTransfer` is a 2-method interface (`A-4`).
- `internal/node/host/direct.go` implements the TLS 1.3 protocol without importing `internal/tunnel/tls` or `internal/node`.
- Real `net.ListenConfig` and `tls.Dialer` calls live solely in `internal/node/host/readiness.go` so `forbidigo` stays unchanged and unit tests use `net.Pipe()` (`A-14`).
