from __future__ import annotations

import math
import os
import threading
from collections.abc import Mapping
from pathlib import Path
from typing import Protocol, runtime_checkable

import numpy as np

from duq_voice.config import ConfigError
from duq_voice.speech import SAMPLE_RATE


@runtime_checkable
class SpeakerVerifier(Protocol):
    """Speaker embedding extraction and single-owner verification interface."""

    def extract_embedding(self, pcm_s16le: bytes) -> list[float]: ...

    def verify(self, pcm_s16le: bytes) -> tuple[bool, float]: ...

    def set_owner_embedding(
        self, embedding: list[float], threshold: float | None = None
    ) -> tuple[bool, int]: ...

    def has_owner(self) -> bool: ...


DEFAULT_SPEAKER_THRESHOLD: float = 0.25


def speaker_threshold_from_env(env: Mapping[str, str] | None = None) -> float:
    """Parse and validate DUQ_VOICE_SPEAKER_THRESHOLD from environment."""
    source = os.environ if env is None else env
    raw = source.get("DUQ_VOICE_SPEAKER_THRESHOLD", str(DEFAULT_SPEAKER_THRESHOLD))
    try:
        value = float(raw)
    except ValueError as exc:
        raise ConfigError(f"DUQ_VOICE_SPEAKER_THRESHOLD must be a number, got {raw!r}") from exc
    if not (value >= 0.0):
        raise ConfigError(f"DUQ_VOICE_SPEAKER_THRESHOLD must be >= 0.0, got {value}")
    return value


class SherpaSpeakerVerifier:
    """Speaker embedding extraction and cosine verification over sherpa-onnx."""

    _MIN_PCM_BYTES: int = SAMPLE_RATE  # 0.5 s @ 16 kHz mono s16le (enrollment floor)
    _VERIFY_MIN_PCM_BYTES: int = 9600  # 0.30 s = 15 frames @ 16 kHz mono s16le
    _SHORT_UTT_BYTES: int = SAMPLE_RATE * 2  # 1.0 s = 32000 bytes @ 16 kHz mono s16le
    _ADAPT_MIN_PCM_BYTES: int = SAMPLE_RATE * 3  # 1.5 s @ 16 kHz mono s16le = 48000 bytes
    _ADAPT_MIN_SCORE: float = 0.35
    _ADAPT_ALPHA: float = 0.20
    _FRAME_SAMPLES: int = SAMPLE_RATE // 50  # 20 ms @ 16 kHz
    _MIN_ACTIVE_RMS: float = 80.0 / 32768.0
    _REL_ACTIVE_RMS: float = 0.08
    _NEAR_FIELD_REL_RMS: float = 0.35
    _HIGH_FG_REL_RMS: float = 0.55
    _MIN_BARGE_BYTES: int = 12800  # 0.40 s = 20 frames @ 16 kHz mono s16le
    _MIN_BARGE_SAMPLES: int = 6400
    _BARGE_TAIL_MIN_SAMPLES: int = 16000  # 1.00 s accumulated double-talk
    _BARGE_TAIL_SAMPLES: int = 9600  # latest 0.60 s post-AEC-convergence tail

    def __init__(
        self, model_path: Path, default_threshold: float = DEFAULT_SPEAKER_THRESHOLD
    ) -> None:
        import sherpa_onnx

        cfg = sherpa_onnx.SpeakerEmbeddingExtractorConfig(
            model=str(model_path),
            num_threads=2,
            provider="cpu",
        )
        self._extractor = sherpa_onnx.SpeakerEmbeddingExtractor(cfg)
        self._threshold = default_threshold
        self._owner: np.ndarray | None = None
        self._adapted: np.ndarray | None = None
        self._lock = threading.Lock()

    @classmethod
    def _active_frames(cls, samples: np.ndarray, rel_rms: float) -> np.ndarray | None:
        num_frames = int(samples.size) // cls._FRAME_SAMPLES
        if num_frames <= 0:
            return None
        frames = samples[: num_frames * cls._FRAME_SAMPLES].reshape(num_frames, cls._FRAME_SAMPLES)
        frame_rms = np.sqrt(np.mean(frames * frames, axis=1))
        peak_rms = float(np.max(frame_rms))
        gate = max(cls._MIN_ACTIVE_RMS, rel_rms * peak_rms)
        return frames[frame_rms >= gate].reshape(-1)

    @classmethod
    def _trim_silence(cls, samples: np.ndarray) -> np.ndarray:
        voiced = cls._active_frames(samples, cls._REL_ACTIVE_RMS)
        if voiced is None or voiced.size < cls._MIN_PCM_BYTES // 2:
            return samples
        return voiced

    @classmethod
    def _extract_near_field(
        cls,
        samples: np.ndarray,
        rel_rms: float = _NEAR_FIELD_REL_RMS,
        min_samples: int | None = None,
    ) -> np.ndarray | None:
        voiced = cls._active_frames(samples, rel_rms)
        if voiced is None:
            return None
        floor_samples = cls._MIN_PCM_BYTES // 2 if min_samples is None else min_samples
        if voiced.size < floor_samples or voiced.size >= int(samples.size * 0.85):
            return None
        return voiced

    def _compute_embedding_from_samples(self, samples: np.ndarray) -> np.ndarray | None:
        stream = self._extractor.create_stream()
        stream.accept_waveform(SAMPLE_RATE, samples)
        stream.input_finished()
        raw = self._extractor.compute(stream)
        vec = np.asarray(raw, dtype=np.float32)
        norm = float(np.linalg.norm(vec))
        if norm <= 0.0 or not math.isfinite(norm):
            return None
        return vec / norm

    def extract_embedding(self, pcm_s16le: bytes) -> list[float]:
        n = len(pcm_s16le) - (len(pcm_s16le) % 2)
        if n < self._MIN_PCM_BYTES:
            return []
        samples = np.frombuffer(pcm_s16le[:n], dtype=np.int16).astype(np.float32) / 32768.0
        unit = self._compute_embedding_from_samples(self._trim_silence(samples))
        return [float(x) for x in unit] if unit is not None else []

    def set_owner_embedding(
        self, embedding: list[float], threshold: float | None = None
    ) -> tuple[bool, int]:
        with self._lock:
            self._adapted = None
            if not embedding:
                self._owner = None
                if threshold is not None and threshold > 0.0:
                    self._threshold = float(threshold)
                return False, 0
            vec = np.asarray(embedding, dtype=np.float32)
            expected_dim = int(self._extractor.dim)
            if expected_dim > 0 and vec.shape != (expected_dim,):
                raise ValueError(
                    f"embedding dimension mismatch: expected {expected_dim}, got {vec.shape}"
                )
            norm = float(np.linalg.norm(vec))
            if norm <= 0.0 or not math.isfinite(norm):
                raise ValueError("embedding norm must be positive and finite")
            self._owner = vec / norm
            if threshold is not None and threshold > 0.0:
                self._threshold = float(threshold)
            return True, int(vec.size)

    def has_owner(self) -> bool:
        with self._lock:
            return self._owner is not None

    @staticmethod
    def _cosine_score(owner: np.ndarray, adapted: np.ndarray | None, probe: np.ndarray) -> float:
        anchor_score = float(np.dot(owner, probe))
        return (
            max(anchor_score, float(np.dot(adapted, probe)))
            if adapted is not None
            else anchor_score
        )

    def _score_and_adapt(
        self,
        owner: np.ndarray,
        adapted: np.ndarray | None,
        threshold: float,
        probe: np.ndarray,
        pcm_bytes: int,
    ) -> float:
        anchor_score = float(np.dot(owner, probe))
        score = self._cosine_score(owner, adapted, probe)
        if (
            anchor_score >= max(threshold + 0.10, self._ADAPT_MIN_SCORE)
            and pcm_bytes >= self._ADAPT_MIN_PCM_BYTES
        ):
            with self._lock:
                if self._owner is owner:
                    if self._adapted is None:
                        self._adapted = probe.copy()
                    else:
                        blended = (1.0 - self._ADAPT_ALPHA) * self._adapted + (
                            self._ADAPT_ALPHA * probe
                        )
                        norm = float(np.linalg.norm(blended))
                        if norm > 0.0 and math.isfinite(norm):
                            self._adapted = blended / norm
        return score

    def verify(self, pcm_s16le: bytes) -> tuple[bool, float]:
        with self._lock:
            owner = self._owner
            adapted = self._adapted
            threshold = self._threshold
        if owner is None:
            return True, 1.0
        n = len(pcm_s16le) - (len(pcm_s16le) % 2)
        if n < self._VERIFY_MIN_PCM_BYTES:
            return True, 0.0
        is_short = n < self._SHORT_UTT_BYTES
        effective_threshold = max(0.14, threshold - 0.11) if is_short else threshold
        min_near_samples = self._VERIFY_MIN_PCM_BYTES // 2 if is_short else self._MIN_PCM_BYTES // 2
        raw_samples = np.frombuffer(pcm_s16le[:n], dtype=np.int16).astype(np.float32) / 32768.0
        probe = self._compute_embedding_from_samples(self._trim_silence(raw_samples))
        if probe is None:
            return True, 0.0
        score = self._score_and_adapt(owner, adapted, threshold, probe, len(pcm_s16le))
        if score < effective_threshold:
            for rel_rms in (self._NEAR_FIELD_REL_RMS, self._HIGH_FG_REL_RMS):
                candidate = self._extract_near_field(raw_samples, rel_rms, min_near_samples)
                if candidate is None:
                    continue
                near_probe = self._compute_embedding_from_samples(candidate)
                if near_probe is not None:
                    near_score = self._score_and_adapt(
                        owner, adapted, threshold, near_probe, int(candidate.size) * 2
                    )
                    score = max(score, near_score)
        return score >= effective_threshold, score

    def verify_barge_in(self, pcm_s16le: bytes) -> tuple[bool, float]:
        with self._lock:
            owner = self._owner
            adapted = self._adapted
            threshold = self._threshold
        if owner is None:
            return True, 1.0
        n = len(pcm_s16le) - (len(pcm_s16le) % 2)
        if n < self._MIN_BARGE_BYTES:
            return False, 0.0
        barge_threshold = (
            max(0.18, threshold - 0.06) if adapted is not None else max(0.15, threshold - 0.09)
        )
        raw_samples = np.frombuffer(pcm_s16le[:n], dtype=np.int16).astype(np.float32) / 32768.0
        voiced = self._active_frames(raw_samples, self._REL_ACTIVE_RMS)
        trimmed = (
            voiced if voiced is not None and voiced.size >= self._MIN_BARGE_SAMPLES else raw_samples
        )
        probe = self._compute_embedding_from_samples(trimmed)
        if probe is None:
            return False, 0.0
        score = self._cosine_score(owner, adapted, probe)
        if score < barge_threshold:
            for rel_rms in (self._NEAR_FIELD_REL_RMS, self._HIGH_FG_REL_RMS):
                candidate = self._extract_near_field(raw_samples, rel_rms, self._MIN_BARGE_SAMPLES)
                if candidate is None:
                    continue
                near_probe = self._compute_embedding_from_samples(candidate)
                if near_probe is not None:
                    score = max(score, self._cosine_score(owner, adapted, near_probe))
        if score < barge_threshold and raw_samples.size >= self._BARGE_TAIL_MIN_SAMPLES:
            tail_probe = self._compute_embedding_from_samples(
                raw_samples[-self._BARGE_TAIL_SAMPLES :]
            )
            if tail_probe is not None:
                score = max(score, self._cosine_score(owner, adapted, tail_probe))
        return score >= barge_threshold, score
