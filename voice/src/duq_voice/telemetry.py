from __future__ import annotations

import re
import secrets
import time

from duq_voice.gen.duq.voice.v1 import voice_pb2

_TRACEPARENT_RE = re.compile(r"^00-([0-9a-f]{32})-([0-9a-f]{16})-[0-9a-f]{2}$")
_ZERO_TRACE_ID = "0" * 32
_ZERO_SPAN_ID = "0" * 16
_MAX_ATTR_VALUE_LEN = 256
_BLOCKED_ATTR_SUBSTRINGS = (
    "api_key",
    "audio",
    "authorization",
    "base64",
    "bearer",
    "cookie",
    "opus_frame",
    "password",
    "pcm_b64",
    "secret",
    "token",
)


def unix_ms_now() -> int:
    """Return current wall-clock Unix timestamp in milliseconds."""
    return time.time_ns() // 1_000_000


def elapsed_ms(start_ns: int) -> int:
    """Return non-negative elapsed milliseconds since start_ns (time.monotonic_ns)."""
    return max(0, (time.monotonic_ns() - start_ns) // 1_000_000)


def new_traceparent() -> str:
    """Generate a new sampled W3C traceparent header (00-<32hex>-<16hex>-01)."""
    return f"00-{secrets.token_hex(16)}-{secrets.token_hex(8)}-01"


def valid_traceparent(value: str) -> bool:
    """Return True if value is a syntactically valid non-zero W3C traceparent v00."""
    match = _TRACEPARENT_RE.fullmatch(value.strip())
    if match is None:
        return False
    trace_id, span_id = match.groups()
    return trace_id != _ZERO_TRACE_ID and span_id != _ZERO_SPAN_ID


def resolve_traceparent(incoming: str) -> str:
    """Return incoming traceparent when valid, otherwise generate a fresh one."""
    cleaned = incoming.strip()
    if valid_traceparent(cleaned):
        return cleaned
    return new_traceparent()


def format_attributes(fields: dict[str, object]) -> dict[str, str]:
    """Convert safe scalar fields into bounded string attributes, skipping bytes and secrets."""
    attrs: dict[str, str] = {}
    for key, val in fields.items():
        if val is None or isinstance(val, (bytes, bytearray, memoryview)):
            continue
        lower_key = key.lower()
        if lower_key == "pcm" or any(tok in lower_key for tok in _BLOCKED_ATTR_SUBSTRINGS):
            continue
        if isinstance(val, bool):
            attrs[key] = "true" if val else "false"
        else:
            attrs[key] = str(val)[:_MAX_ATTR_VALUE_LEN]
    return attrs


def make_telemetry_event(
    name: str,
    *,
    duration_ms: int = 0,
    ok: bool = True,
    unix_ms: int | None = None,
    **fields: object,
) -> voice_pb2.TelemetryEvent:
    """Build a compact TelemetryEvent protobuf with bounded string attributes."""
    return voice_pb2.TelemetryEvent(
        name=name,
        duration_ms=max(0, int(duration_ms)),
        ok=bool(ok),
        attributes=format_attributes(fields),
        unix_ms=unix_ms_now() if unix_ms is None else int(unix_ms),
    )
