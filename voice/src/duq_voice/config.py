from __future__ import annotations

import os
from collections.abc import Mapping
from dataclasses import dataclass
from pathlib import Path


class ConfigError(ValueError):
    """Raised when environment configuration is missing or invalid."""


@dataclass(frozen=True, slots=True)
class Settings:
    """Validated service settings parsed from environment variables."""

    grpc_addr: str
    models_dir: Path
    arbitration_ms: int
    rtt_margin_ms: int
    barge_in_min_rms: float = 180.0
    speech_min_rms: float = 90.0
    speaker_threshold: float = 0.42

    @classmethod
    def from_env(cls, env: Mapping[str, str] | None = None) -> Settings:
        source = os.environ if env is None else env

        grpc_addr = source.get("DUQ_VOICE_GRPC_ADDR", ":9094").strip()
        if not grpc_addr:
            raise ConfigError("DUQ_VOICE_GRPC_ADDR must not be empty")

        models_dir_raw = source.get("DUQ_VOICE_MODELS_DIR", "/var/lib/duq/voice").strip()
        if not models_dir_raw:
            raise ConfigError("DUQ_VOICE_MODELS_DIR must not be empty")
        models_dir = Path(models_dir_raw)

        arbitration_ms = _parse_int(
            source.get("DUQ_VOICE_ARBITRATION_MS", "150"),
            "DUQ_VOICE_ARBITRATION_MS",
            min_value=1,
        )
        rtt_margin_ms = _parse_int(
            source.get("DUQ_VOICE_RTT_MARGIN_MS", "1200"),
            "DUQ_VOICE_RTT_MARGIN_MS",
            min_value=0,
        )
        barge_in_min_rms = _parse_float(
            source.get("DUQ_VOICE_BARGE_IN_MIN_RMS", "180"),
            "DUQ_VOICE_BARGE_IN_MIN_RMS",
            min_value=0.0,
        )
        speech_min_rms = _parse_float(
            source.get("DUQ_VOICE_SPEECH_MIN_RMS", "90"),
            "DUQ_VOICE_SPEECH_MIN_RMS",
            min_value=0.0,
        )
        speaker_threshold = _parse_float(
            source.get("DUQ_VOICE_SPEAKER_THRESHOLD", "0.42"),
            "DUQ_VOICE_SPEAKER_THRESHOLD",
            min_value=0.0,
        )

        return cls(
            grpc_addr=grpc_addr,
            models_dir=models_dir,
            arbitration_ms=arbitration_ms,
            rtt_margin_ms=rtt_margin_ms,
            barge_in_min_rms=barge_in_min_rms,
            speech_min_rms=speech_min_rms,
            speaker_threshold=speaker_threshold,
        )


def _parse_int(raw: str, name: str, *, min_value: int) -> int:
    try:
        value = int(raw)
    except ValueError as exc:
        raise ConfigError(f"{name} must be an integer, got {raw!r}") from exc
    if value < min_value:
        raise ConfigError(f"{name} must be >= {min_value}, got {value}")
    return value


def _parse_float(raw: str, name: str, *, min_value: float) -> float:
    try:
        value = float(raw)
    except ValueError as exc:
        raise ConfigError(f"{name} must be a number, got {raw!r}") from exc
    if not (value >= min_value):
        raise ConfigError(f"{name} must be >= {min_value}, got {value}")
    return value
