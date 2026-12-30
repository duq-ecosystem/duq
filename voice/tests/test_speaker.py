from __future__ import annotations

import struct
import sys
from pathlib import Path
from types import SimpleNamespace

import numpy as np
import pytest

from duq_voice.config import ConfigError
from duq_voice.speaker import (
    SherpaSpeakerVerifier,
    SpeakerVerifier,
    speaker_threshold_from_env,
)


def test_speaker_threshold_from_env_valid_and_invalid() -> None:
    assert speaker_threshold_from_env({}) == 0.25
    assert speaker_threshold_from_env({"DUQ_VOICE_SPEAKER_THRESHOLD": "0.55"}) == 0.55
    assert speaker_threshold_from_env({"DUQ_VOICE_SPEAKER_THRESHOLD": "0"}) == 0.0

    for raw in ("-0.1", "nan", "bad"):
        with pytest.raises(ConfigError, match="DUQ_VOICE_SPEAKER_THRESHOLD"):
            speaker_threshold_from_env({"DUQ_VOICE_SPEAKER_THRESHOLD": raw})


def test_sherpa_speaker_verifier_extraction_and_verification(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    created_configs: list[SimpleNamespace] = []

    class _FakeStream:
        def __init__(self) -> None:
            self.samples: np.ndarray | None = None
            self.sample_rate: int = 0
            self.finished = False

        def accept_waveform(self, sr: int, samples: np.ndarray) -> None:
            self.sample_rate = sr
            self.samples = samples

        def input_finished(self) -> None:
            self.finished = True

    class _FakeExtractor:
        dim = 4

        def __init__(self, cfg: SimpleNamespace) -> None:
            created_configs.append(cfg)

        def create_stream(self) -> _FakeStream:
            return _FakeStream()

        def compute(self, stream: _FakeStream) -> list[float]:
            assert stream.sample_rate == 16000
            assert stream.finished is True
            assert stream.samples is not None
            mean_val = float(np.mean(stream.samples))
            if abs(mean_val) < 1e-6:
                return [0.0, 0.0, 0.0, 0.0]
            if mean_val > 0:
                return [3.0, 4.0, 0.0, 0.0]
            return [0.0, 0.0, 3.0, 4.0]

    fake_sherpa = SimpleNamespace(
        SpeakerEmbeddingExtractorConfig=lambda model, num_threads, provider: SimpleNamespace(
            model=model, num_threads=num_threads, provider=provider
        ),
        SpeakerEmbeddingExtractor=_FakeExtractor,
    )
    monkeypatch.setitem(sys.modules, "sherpa_onnx", fake_sherpa)

    verifier = SherpaSpeakerVerifier(tmp_path / "speaker.onnx", default_threshold=0.42)
    assert isinstance(verifier, SpeakerVerifier)
    assert len(created_configs) == 1
    assert created_configs[0].model == str(tmp_path / "speaker.onnx")
    assert created_configs[0].num_threads == 2
    assert created_configs[0].provider == "cpu"

    # Too short (< 0.5s = 16000 bytes) returns []
    assert verifier.extract_embedding(b"\x01\x00" * 7999) == []
    # Odd trailing byte is trimmed cleanly when >= 16000 bytes
    assert len(verifier.extract_embedding((b"\x01\x00" * 8000) + b"\xff")) == 4
    # Zero norm embedding returns []
    assert verifier.extract_embedding(b"\x00\x00" * 8000) == []

    # Valid positive PCM -> L2 normalized [0.6, 0.8, 0.0, 0.0]
    pos_pcm = struct.pack("<8000h", *([1000] * 8000))
    neg_pcm = struct.pack("<8000h", *([-1000] * 8000))
    pos_emb = verifier.extract_embedding(pos_pcm)
    assert len(pos_emb) == 4
    assert np.allclose(pos_emb, [0.6, 0.8, 0.0, 0.0], atol=1e-5)

    # No owner set -> open-door (True, 1.0)
    assert verifier.has_owner() is False
    assert verifier.verify(neg_pcm) == (True, 1.0)

    # Invalid owner embeddings raise ValueError
    with pytest.raises(ValueError, match="mismatch"):
        verifier.set_owner_embedding([1.0, 0.0])
    with pytest.raises(ValueError, match="norm"):
        verifier.set_owner_embedding([0.0, 0.0, 0.0, 0.0])
    with pytest.raises(ValueError, match="norm"):
        verifier.set_owner_embedding([float("nan"), 0.0, 0.0, 0.0])

    # Set owner embedding (unnormalized) + threshold
    active, dim = verifier.set_owner_embedding([3.0, 4.0, 0.0, 0.0], threshold=0.5)
    assert (active, dim) == (True, 4)
    assert verifier.has_owner() is True

    # Too short probe when owner is set -> (True, 0.0)
    assert verifier.verify(b"\x01\x00" * 100) == (True, 0.0)

    # Matching speaker vs foreign speaker
    matched_owner, score_owner = verifier.verify(pos_pcm)
    assert matched_owner is True
    assert abs(score_owner - 1.0) < 1e-5

    matched_foreign, score_foreign = verifier.verify(neg_pcm)
    assert matched_foreign is False
    assert abs(score_foreign) < 1e-5

    # Clear owner embedding
    assert verifier.set_owner_embedding([]) == (False, 0)
    assert verifier.has_owner() is False
    assert verifier.verify(neg_pcm) == (True, 1.0)

    # Trailing silence frames are stripped before pooling when >=0.5s (8000 samples) voiced exists;
    # without trimming, the -150 silence tail drags mean_val negative -> [0, 0, 0.6, 0.8].
    voiced_plus_long_negative_tail = struct.pack("<128000h", *([2000] * 8000 + [-150] * 120000))
    trimmed_emb = verifier.extract_embedding(voiced_plus_long_negative_tail)
    assert np.allclose(trimmed_emb, [0.6, 0.8, 0.0, 0.0], atol=1e-5)

    # Boundary checks on _trim_silence: <1 frame, <8000 samples (untrimmed), ==8000 (trimmed).
    short_arr = np.full(319, 0.25, dtype=np.float32)
    assert SherpaSpeakerVerifier._trim_silence(short_arr).size == 319

    below_min = np.concatenate(
        [np.full(24 * 320, 0.5, dtype=np.float32), np.zeros(10 * 320, dtype=np.float32)]
    )
    assert SherpaSpeakerVerifier._trim_silence(below_min).size == 34 * 320

    exact_min = np.concatenate(
        [np.full(25 * 320, 0.5, dtype=np.float32), np.zeros(10 * 320, dtype=np.float32)]
    )
    assert SherpaSpeakerVerifier._trim_silence(exact_min).size == 8000
