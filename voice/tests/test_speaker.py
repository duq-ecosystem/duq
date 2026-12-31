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

    # Too short probe (< 9600 B = 4800 samples) when owner is set -> (True, 0.0)
    assert verifier.verify(b"\x01\x00" * 4799) == (True, 0.0)
    assert verifier.verify(struct.pack("<4800h", *([-1000] * 4800)))[0] is False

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


def test_sherpa_speaker_verifier_anchored_online_adaptation(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    class _FakeStream:
        def __init__(self) -> None:
            self.samples: np.ndarray | None = None

        def accept_waveform(self, sr: int, samples: np.ndarray) -> None:
            self.samples = samples

        def input_finished(self) -> None:
            pass

    class _FakeExtractor:
        dim = 4

        def __init__(self, cfg: SimpleNamespace) -> None:
            pass

        def create_stream(self) -> _FakeStream:
            return _FakeStream()

        def compute(self, stream: _FakeStream) -> list[float]:
            assert stream.samples is not None
            level = round(float(np.mean(stream.samples)) * 32768.0)
            if level == 1000:
                return [1.0, 0.0, 0.0, 0.0]
            if level == 2000:
                # Shifted mic high-confidence: dot with [1, 0, 0, 0] = 0.70 >= max(0.5+0.15, 0.40)
                return [0.70, math.sqrt(1.0 - 0.70**2), 0.0, 0.0]
            if level == 3000:
                # Stronger shifted mic: below owner threshold (0.35 < 0.50), but matches adapted!
                return [0.35, math.sqrt(1.0 - 0.35**2), 0.0, 0.0]
            if level == 4000:
                # Low-score probe: dot with owner = 0.55 < 0.60 at threshold=0.50 (no adapt)
                return [0.55, 0.0, math.sqrt(1.0 - 0.55**2), 0.0]
            if level == 5000:
                # Below _ADAPT_MIN_SCORE (0.34 < 0.35)
                return [0.34, 0.0, math.sqrt(1.0 - 0.34**2), 0.0]
            if level == 6000:
                # Above _ADAPT_MIN_SCORE (0.351 >= 0.35)
                return [0.351, 0.0, math.sqrt(1.0 - 0.351**2), 0.0]
            return [0.0, 0.0, 0.0, 1.0]

    import math

    fake_sherpa = SimpleNamespace(
        SpeakerEmbeddingExtractorConfig=lambda model, num_threads, provider: SimpleNamespace(
            model=model, num_threads=num_threads, provider=provider
        ),
        SpeakerEmbeddingExtractor=_FakeExtractor,
    )
    monkeypatch.setitem(sys.modules, "sherpa_onnx", fake_sherpa)

    verifier = SherpaSpeakerVerifier(tmp_path / "speaker.onnx", default_threshold=0.50)
    verifier.set_owner_embedding([1.0, 0.0, 0.0, 0.0], threshold=0.50)
    assert verifier._adapted is None

    def _pcm(val: int, samples: int) -> bytes:
        return struct.pack(f"<{samples}h", *([val] * samples))

    # 1. Before adaptation, shifted-mic probe (level 3000) fails against owner (0.35 < 0.50)
    matched, score = verifier.verify(_pcm(3000, 10000))
    assert matched is False
    assert abs(score - 0.35) < 1e-5
    assert verifier._adapted is None

    # 2. Short (< 1.5s = 48000 bytes) high-confidence utterance does NOT create _adapted
    matched_short, _ = verifier.verify(_pcm(2000, 23999))
    assert matched_short is True
    assert verifier._adapted is None

    # 3. Low-score (< max(0.50 + 0.15, 0.40) = 0.65) long utterance does NOT create _adapted
    matched_low, _ = verifier.verify(_pcm(4000, 24000))
    assert matched_low is True
    assert verifier._adapted is None

    # 4. High-confidence long (>= 1.5s = 48000 bytes) utterance creates _adapted
    matched_adapt, score_adapt = verifier.verify(_pcm(2000, 24000))
    assert matched_adapt is True
    assert abs(score_adapt - 0.70) < 1e-5
    assert verifier._adapted is not None

    # 5. Subsequent stronger shifted-mic probe is now lifted above threshold by _adapted
    matched_after, score_after = verifier.verify(_pcm(3000, 10000))
    assert matched_after is True
    assert score_after > 0.85

    # 6. Second high-confidence long utterance blends _adapted with alpha=0.20
    first_adapted = verifier._adapted.copy()
    verifier.verify(_pcm(1000, 24000))
    assert verifier._adapted is not None
    assert not np.allclose(verifier._adapted, first_adapted)
    assert abs(float(np.linalg.norm(verifier._adapted)) - 1.0) < 1e-5

    # 7. set_owner_embedding resets _adapted; at 0.20/0.25 threshold, 0.35 floor gates adapt
    verifier.set_owner_embedding([1.0, 0.0, 0.0, 0.0], threshold=0.20)
    assert verifier._adapted is None
    assert verifier.verify(_pcm(5000, 24000))[0] is True  # 0.34 >= 0.20, but < 0.35 -> no adapt
    assert verifier._adapted is None
    assert verifier.verify(_pcm(6000, 24000))[0] is True  # 0.35 >= 0.35 -> adapts!
    assert verifier._adapted is not None
    verifier.set_owner_embedding([1.0, 0.0, 0.0, 0.0], threshold=0.25)
    assert verifier._adapted is None
    assert verifier.verify(_pcm(5000, 24000))[0] is True
    assert verifier._adapted is None
    verifier.verify(_pcm(6000, 24000))
    assert verifier._adapted is not None
    verifier.set_owner_embedding([])
    assert verifier._adapted is None


def test_sherpa_speaker_verifier_near_field_windowing(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    class _FakeStream:
        def __init__(self) -> None:
            self.samples: np.ndarray | None = None

        def accept_waveform(self, sr: int, samples: np.ndarray) -> None:
            self.samples = samples

        def input_finished(self) -> None:
            pass

    class _FakeExtractor:
        dim = 4

        def __init__(self, cfg: SimpleNamespace) -> None:
            pass

        def create_stream(self) -> _FakeStream:
            return _FakeStream()

        def compute(self, stream: _FakeStream) -> list[float]:
            assert stream.samples is not None
            mean_val = float(np.mean(stream.samples)) * 32768.0
            if abs(mean_val) < 1e-3:
                return [0.0, 0.0, 0.0, 0.0]
            # Loud positive near-field owner (> 4000) -> strong owner match (1.0)
            if mean_val > 4000.0:
                return [1.0, 0.0, 0.0, 0.0]
            # Mixed buffer (negative background + positive owner) -> 0.17 < 0.25
            if mean_val < -500.0 and float(np.max(stream.samples)) * 32768.0 > 4000.0:
                return [0.17, math.sqrt(1.0 - 0.17**2), 0.0, 0.0]
            # Pure foreign (all negative, no loud owner) -> 0.05 < 0.25
            return [0.05, math.sqrt(1.0 - 0.05**2), 0.0, 0.0]

    import math

    fake_sherpa = SimpleNamespace(
        SpeakerEmbeddingExtractorConfig=lambda model, num_threads, provider: SimpleNamespace(
            model=model, num_threads=num_threads, provider=provider
        ),
        SpeakerEmbeddingExtractor=_FakeExtractor,
    )
    monkeypatch.setitem(sys.modules, "sherpa_onnx", fake_sherpa)

    verifier = SherpaSpeakerVerifier(tmp_path / "speaker.onnx", default_threshold=0.25)
    verifier.set_owner_embedding([1.0, 0.0, 0.0, 0.0], threshold=0.25)

    # 1. Mixed buffer: 5.0s quiet background foreign (-2000) + 1.0s loud near-field owner (+6000).
    # Full buffer (_trim_silence) includes both -> mean < -500 -> score 0.17 < 0.25.
    # Near-field extraction isolates the +6000 segment (>= 0.35 * peak_rms) -> score 1.0 >= 0.25.
    mixed_pcm = struct.pack(
        f"<{80000 + 16000}h",
        *([-2000] * 80000 + [6000] * 16000),
    )
    matched, score = verifier.verify(mixed_pcm)
    assert matched is True
    assert abs(score - 1.0) < 1e-5
    # Near-field segment is 1.0s (< 1.5s _ADAPT_MIN_PCM_BYTES), so _adapted must remain None.
    assert verifier._adapted is None

    # 2. Loud foreign-only buffer with varying loudness (quiet -1000 + loud -6000) still fails.
    foreign_varying_pcm = struct.pack(
        f"<{64000 + 16000}h",
        *([-1000] * 64000 + [-6000] * 16000),
    )
    matched_foreign, score_foreign = verifier.verify(foreign_varying_pcm)
    assert matched_foreign is False
    assert abs(score_foreign - 0.05) < 1e-5

    # 3. Zero-norm full utterance with owner set returns (True, 0.0).
    assert verifier.verify(struct.pack("<8000h", *([0] * 8000))) == (True, 0.0)

    # 4. Near-field returning zero-norm embedding preserves primary score (0.17, not 0.0).
    # Construct buffer with -1500 background and alternating +6000/-6000 loud frames (mean ~ 0).
    alt_loud = [6000, -6000] * 8000
    mixed_zero_near = struct.pack(
        f"<{64000 + 16000}h",
        *([-1500] * 64000 + alt_loud),
    )
    matched_zn, score_zn = verifier.verify(mixed_zero_near)
    assert matched_zn is False
    assert abs(score_zn - 0.17) < 1e-5

    # 5. Boundary checks on _extract_near_field:
    # < 1 frame -> None
    assert SherpaSpeakerVerifier._extract_near_field(np.full(319, 0.5, dtype=np.float32)) is None
    # < 8000 loud samples (24 frames = 7680) -> None
    too_short_near = np.concatenate(
        [np.full(24 * 320, 0.8, dtype=np.float32), np.full(80 * 320, 0.1, dtype=np.float32)]
    )
    assert SherpaSpeakerVerifier._extract_near_field(too_short_near) is None
    # >= 85% loud samples (86 loud + 14 quiet = 100 frames) -> None
    too_much_near = np.concatenate(
        [np.full(86 * 320, 0.8, dtype=np.float32), np.full(14 * 320, 0.1, dtype=np.float32)]
    )
    assert SherpaSpeakerVerifier._extract_near_field(too_much_near) is None
    # Relative RMS threshold boundary: 0.34 * peak excluded, 0.36 * peak included (25 frames = 8000)
    boundary_near = np.concatenate(
        [
            np.full(15 * 320, 1.0, dtype=np.float32),
            np.full(10 * 320, 0.36, dtype=np.float32),
            np.full(75 * 320, 0.34, dtype=np.float32),
        ]
    )
    extracted = SherpaSpeakerVerifier._extract_near_field(boundary_near)
    assert extracted is not None
    assert extracted.size == 25 * 320

    # 6. Double-talk verify_barge_in & short (< 1.0 s = 32000 B) half-duplex verify thresholds:
    # - Short half-duplex (< 32000 B) uses max(0.14, threshold - 0.11) (= 0.14 at 0.25):
    short_mixed_15999 = struct.pack(f"<{11199 + 4800}h", *([-1500] * 11199 + [6000, -6000] * 2400))
    long_mixed_16000 = struct.pack(f"<{11200 + 4800}h", *([-1500] * 11200 + [6000, -6000] * 2400))
    assert verifier.verify(short_mixed_15999)[0] is True  # 31998 B < 32000 B: 0.17 >= 0.14
    assert verifier.verify(long_mixed_16000)[0] is False  # 32000 B >= 32000 B: 0.17 < 0.25
    # - Short near-field min_samples = 4800 passes when < 32000 B, fails when >= 32000 B:
    short_nf_4800 = struct.pack(f"<{11000 + 4800}h", *([-2000] * 11000 + [6000] * 4800))
    long_nf_4800 = struct.pack(f"<{12000 + 4800}h", *([-2000] * 12000 + [6000] * 4800))
    assert verifier.verify(short_nf_4800) == (True, 1.0)
    assert verifier.verify(long_nf_4800)[0] is False
    # - Short probe (< 12800 bytes = 400 ms) returns (False, 0.0); exact 12800 bytes verifies!
    assert verifier.verify_barge_in(b"\x01\x00" * 6399) == (False, 0.0)
    assert verifier.verify_barge_in(struct.pack("<6400h", *([6000] * 6400)))[0] is True
    # - Zero-norm probe returns (False, 0.0) when owner is enrolled
    assert verifier.verify_barge_in(struct.pack("<8000h", *([0] * 8000))) == (False, 0.0)
    # - Unadapted double-talk AEC score 0.17 (< 0.25 half-duplex, >= 0.16 barge-in) succeeds!
    assert verifier.verify(mixed_zero_near)[0] is False
    matched_barge, score_barge = verifier.verify_barge_in(mixed_zero_near)
    assert matched_barge is True
    assert abs(score_barge - 0.17) < 1e-5
    # - Once _adapted is calibrated, barge_threshold rises to max(0.18, threshold - 0.06) = 0.19,
    #   blocking 0.17 Piper TTS self-echo spikes while matching adapted owner!
    verifier._adapted = np.asarray([0.0, 0.0, 0.0, 1.0], dtype=np.float32)
    assert verifier.verify_barge_in(mixed_zero_near)[0] is False  # 0.17 < 0.19!
    verifier._adapted = None
    # - Pure foreign score 0.05 (< 0.16) is still rejected
    matched_foreign_barge, score_foreign_barge = verifier.verify_barge_in(foreign_varying_pcm)
    assert matched_foreign_barge is False
    assert abs(score_foreign_barge - 0.05) < 1e-5
    # - Lower threshold floors unadapted barge_threshold at 0.15 (0.20 - 0.09 = 0.11 -> 0.15)
    verifier.set_owner_embedding([1.0, 0.0, 0.0, 0.0], threshold=0.20)
    assert verifier.verify(short_mixed_15999)[0] is True  # max(0.14, 0.09) = 0.14
    assert verifier.verify(struct.pack("<4800h", *([-2000] * 4800)))[0] is False  # 0.05 < 0.14
    assert verifier.verify_barge_in(mixed_zero_near)[0] is True
    assert verifier.verify_barge_in(foreign_varying_pcm)[0] is False
    verifier._adapted = np.asarray([0.0, 0.0, 0.0, 1.0], dtype=np.float32)
    assert verifier.verify_barge_in(mixed_zero_near)[0] is False  # max(0.18, 0.14) = 0.18 > 0.17!
    verifier._adapted = None
    # - Near-field fallback inside verify_barge_in lifts mixed buffer when threshold=0.35 -> 0.25
    verifier.set_owner_embedding([1.0, 0.0, 0.0, 0.0], threshold=0.35)
    matched_nf_barge, score_nf_barge = verifier.verify_barge_in(mixed_pcm)
    assert matched_nf_barge is True
    assert abs(score_nf_barge - 1.0) < 1e-5
    # - Adapted embedding also participates in verify_barge_in
    verifier._adapted = np.asarray([0.0, 1.0, 0.0, 0.0], dtype=np.float32)
    matched_ad_barge, score_ad_barge = verifier.verify_barge_in(foreign_varying_pcm)
    assert matched_ad_barge is True
    assert score_ad_barge > 0.99
    # - No owner enrolled -> (True, 1.0)
    verifier.set_owner_embedding([])
    assert verifier.verify_barge_in(foreign_varying_pcm) == (True, 1.0)

    # 7. High-RMS background video (-2500 = 0.417 * 6000 >= 0.35 * peak, so 0.35 keeps 100% >= 85%
    # and returns None) is stripped by the 0.55 relative-RMS active-frames pass in both verify and
    # verify_barge_in, isolating +6000 owner syllables (1.0s out of 3.0s)!
    verifier.set_owner_embedding([1.0, 0.0, 0.0, 0.0], threshold=0.25)
    loud_bg_video_plus_owner = struct.pack(
        f"<{32000 + 16000}h",
        *([-2500] * 32000 + [6000] * 16000),
    )
    assert (
        SherpaSpeakerVerifier._extract_near_field(
            np.frombuffer(loud_bg_video_plus_owner, dtype=np.int16).astype(np.float32) / 32768.0
        )
        is None
    )
    matched_hi_utt, score_hi_utt = verifier.verify(loud_bg_video_plus_owner)
    assert matched_hi_utt is True
    assert abs(score_hi_utt - 1.0) < 1e-5
    matched_hi_barge, score_hi_barge = verifier.verify_barge_in(loud_bg_video_plus_owner)
    assert matched_hi_barge is True
    assert abs(score_hi_barge - 1.0) < 1e-5

    # 8. Barge-in silence-trimming and 6400-sample floor boundaries:
    # - 20 voiced owner frames (6400 samples) + 40 negative silence frames (-150 < 0.08*6000)
    #   is trimmed to 6400 owner samples -> score 1.0; 19 voiced owner frames (6080 < 6400) + 40
    #   strong negative quiet frames (-450 < 0.08*6000=480) is NOT trimmed -> mean < 0 -> rejected!
    barge_trimmed_ok = struct.pack(
        f"<{6400 + 12800}h",
        *([6000] * 6400 + [-150] * 12800),
    )
    assert verifier.verify_barge_in(barge_trimmed_ok)[0] is True
    barge_untrimmed_short = struct.pack(
        f"<{6080 + 80000}h",
        *([6000] * 6080 + [-470] * 80000),
    )
    assert verifier.verify_barge_in(barge_untrimmed_short)[0] is False
    # - _extract_near_field min_samples floor: 20 loud frames (6400) fails default 8000, passes 6400
    barge_nf_6400 = struct.pack(
        f"<{32000 + 6400}h",
        *([-2500] * 32000 + [6000] * 6400),
    )
    assert verifier.verify(barge_nf_6400)[0] is False
    assert verifier.verify_barge_in(barge_nf_6400)[0] is True

    # 9. Post-AEC-convergence 0.60 s (9600-sample) tail scoring when raw_samples >= 16000 (1.0 s):
    # Early 0.5 s loud AEC echo (-5500) + latest 0.60 s owner (+5500) have equal RMS (so 0.35 & 0.55
    # keep 100% >= 85% -> None, and full-buffer mean == -500 -> rejected if < 16000 samples),
    # while at >= 16000 samples the latest 9600-sample tail is pure +5500 owner -> score 1.0!
    early_aec_short = struct.pack(
        f"<{7999 + 8000}h",
        *([-5600] * 7999 + [5500] * 8000),
    )
    assert verifier.verify_barge_in(early_aec_short)[0] is False
    early_aec_then_clean_tail = struct.pack(
        f"<{6400 + 9600}h",
        *([-6000] * 6400 + [5500] * 9600),
    )
    matched_tail, score_tail = verifier.verify_barge_in(early_aec_then_clean_tail)
    assert matched_tail is True
    assert abs(score_tail - 1.0) < 1e-5
