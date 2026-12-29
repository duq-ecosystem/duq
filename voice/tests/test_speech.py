from __future__ import annotations

import io
import struct
import wave

import numpy as np

from duq_voice.speech import (
    FRAME_BYTES,
    GtcrnDenoiser,
    OggOpusWriter,
    Recognizer,
    SileroVad,
    SmartTurnDetector,
    SpeakerVerifier,
    SpeechDenoiser,
    Synthesizer,
    _ogg_crc,
    clean_tts_text,
    decode_ogg_opus,
    decode_opus_frame,
    decode_wav_pcm,
    encode_ogg_opus,
    encode_opus_frame,
    pcm_rms,
    pcm_to_opus_frames,
    resample_pcm_s16le,
    split_clauses,
    split_sentences,
)
from tests.conftest import FakeRecognizer, FakeSynthesizer


def test_protocols_are_single_method() -> None:
    rec: Recognizer = FakeRecognizer(default_text="привет")
    syn: Synthesizer = FakeSynthesizer()
    assert rec.transcribe_pcm(b"\x00" * 640) == "привет"
    assert len(syn.synthesize_pcm("привет")) == 640 * 10


def test_split_clauses_respects_min_length_and_delimiters() -> None:
    clauses = split_clauses("Первая фраза. Вторая фраза!")
    assert clauses == ["Первая фраза.", "Вторая фраза!"]

    short_then_long = split_clauses("Да, и это всё хорошо.")
    assert short_then_long == ["Да, и это всё хорошо."]


def test_opus_frame_and_ogg_roundtrip() -> None:
    pcm_frame = b"\x00\x00" * 320  # 20 ms @ 16 kHz mono s16le
    encoded = encode_opus_frame(pcm_frame)
    assert isinstance(encoded, bytes)
    assert len(encoded) > 0
    decoded = decode_opus_frame(encoded)
    assert len(decoded) == 640

    ogg = encode_ogg_opus(pcm_frame * 5)
    assert ogg.startswith(b"OggS")
    assert ogg[4] == 0
    assert ogg[5] == 0x02
    assert ogg[26] == 1
    assert ogg[28:36] == b"OpusHead"
    assert ogg[36] == 1
    assert ogg[37] == 1
    assert int.from_bytes(ogg[40:44], "little") == 16000
    assert _ogg_crc(b"OggS") == 0x5FB0A94F
    assert _ogg_crc(b"\x01\x02\x03\x04") == 0xBE33EAB6
    assert ogg.count(b"OpusHead") == 1
    pcm_out, duration_ms = decode_ogg_opus(ogg)
    assert duration_ms >= 100
    assert len(pcm_out) >= 640 * 5

    writer = OggOpusWriter()
    hdrs = writer.headers()
    assert hdrs.startswith(b"OggS")
    assert b"OpusTags" in hdrs
    assert writer.write_pcm(b"") == b""
    assert writer.write_pcm(pcm_frame) == b""
    eos_page = writer.finish()
    assert eos_page.startswith(b"OggS")
    assert eos_page[5] == 0x04
    assert int.from_bytes(eos_page[18:22], "little") == 2
    assert len(pcm_to_opus_frames(b"\x01\x00" * 320 + b"\x02\x00" * 100)) == 2
    assert pcm_to_opus_frames(b"") == []


def test_long_ogg_pagination_and_clean_tts_text() -> None:
    # >12 seconds (>600 frames) must paginate <=255 lacing segments per page without overflow.
    long_pcm = b"\x00\x00" * 320 * 650
    ogg = encode_ogg_opus(long_pcm)
    assert ogg.count(b"OpusHead") == 1
    assert ogg.count(b"OggS") > 12
    _, dur_ms = decode_ogg_opus(ogg)
    assert dur_ms >= 13000

    assert split_sentences("Привет, друг! Как дела? Всё ок.") == [
        "Привет, друг!",
        "Как дела?",
        "Всё ок.",
    ]
    assert clean_tts_text("Привет, **друг**! Смотри [сайт](https://duq.ai) и `код`.") == (
        "Привет, друг! Смотри сайт и код."
    )
    assert pcm_rms(b"") == 0.0
    assert pcm_rms(b"\xff") == 0.0
    assert pcm_rms(b"\x00\x00" * 320) == 0.0
    assert abs(pcm_rms(b"\xe8\x03" * 320) - 1000.0) < 0.1
    assert abs(pcm_rms(b"\xe8\x03\xff") - 1000.0) < 0.1
    assert abs(pcm_rms(struct.pack("<2h", -1000, 1000)) - 1000.0) < 0.1

    assert split_sentences("") == []
    assert split_sentences("Привет! Как дела?") == ["Привет!", "Как дела?"]
    assert split_clauses("") == []
    assert split_clauses("коротко") == ["коротко"]
    assert split_clauses("Один два три; Четыре пять? Шесть семь!") == [
        "Один два три;",
        "Четыре пять?",
        "Шесть семь!",
    ]
    assert clean_tts_text("# Заголовок\n- пункт\n```py\nx=1\n```\nhttps://duq.ai") == (
        "Заголовок - пункт py x=1 https://duq.ai"
    )
    assert decode_ogg_opus(b"not-ogg") == (b"", 0)


def test_silero_vad_drains_internal_queue() -> None:
    class _StubVad:
        def __init__(self) -> None:
            self.waveforms: list[np.ndarray] = []
            self.pops = 0
            self._empty_calls = 0

        def accept_waveform(self, samples: np.ndarray) -> None:
            self.waveforms.append(samples)

        def is_speech_detected(self) -> bool:
            return True

        def empty(self) -> bool:
            self._empty_calls += 1
            return self._empty_calls > 2

        def pop(self) -> None:
            self.pops += 1

    vad = object.__new__(SileroVad)
    stub = _StubVad()
    vad._vad = stub
    pcm = struct.pack("<2h", 16384, -16384)
    assert vad.is_speech(pcm) is True
    assert stub.pops == 2
    assert len(stub.waveforms) == 1
    assert stub.waveforms[0].dtype == np.float32
    assert np.allclose(stub.waveforms[0], np.array([0.5, -0.5], dtype=np.float32))


def test_smart_turn_detector_uses_raw_probability_threshold(monkeypatch) -> None:
    class _StubOrtSession:
        def __init__(self, prob: float) -> None:
            self._prob = prob

        def get_inputs(self) -> list[object]:
            return [type("_Inp", (), {"name": "input_features"})()]

        def run(self, _names: object, _feed: dict[str, object]) -> list[np.ndarray]:
            return [np.array([[self._prob]], dtype=np.float32)]

    monkeypatch.setattr(
        "duq_voice.speech._whisper_log_mel", lambda s: np.zeros((1, 80, 10), dtype=np.float32)
    )
    det = object.__new__(SmartTurnDetector)
    det._input_name = "input_features"
    det._threshold = 0.65
    det._session = _StubOrtSession(0.40)
    assert det.is_complete(b"\x01\x00" * 320) is False
    det._session = _StubOrtSession(0.75)
    assert det.is_complete(b"\x01\x00" * 320) is True


def _build_wav(pcm_bytes: bytes, *, rate: int, channels: int, sampwidth: int = 2) -> bytes:
    buf = io.BytesIO()
    with wave.open(buf, "wb") as wf:
        wf.setnchannels(channels)
        wf.setsampwidth(sampwidth)
        wf.setframerate(rate)
        wf.writeframes(pcm_bytes)
    return buf.getvalue()


def test_pipeline_wav_decoder_normalizes_stereo_and_non_16khz_audio_to_16khz_mono() -> None:
    # 100 ms of 48 kHz stereo 16-bit 400 Hz tone (4800 stereo frames).
    t = np.arange(4800, dtype=np.float32) / 48000.0
    left = np.round(12000.0 * np.sin(2.0 * np.pi * 400.0 * t)).astype(np.int16)
    right = np.round(6000.0 * np.sin(2.0 * np.pi * 400.0 * t)).astype(np.int16)
    stereo_48k = np.column_stack((left, right)).reshape(-1).tobytes()

    pcm_16k, dur_ms = decode_wav_pcm(_build_wav(stereo_48k, rate=48000, channels=2))
    assert dur_ms == 100
    assert len(pcm_16k) == 1600 * 2  # 100 ms @ 16 kHz mono s16le
    assert 5800.0 < pcm_rms(pcm_16k) < 6900.0  # mean of 12000 and 6000 peak sine -> ~6364 RMS

    # Empty, 8-bit unsigned, 32-bit signed, and upsample 8 kHz -> 16 kHz paths.
    assert decode_wav_pcm(_build_wav(b"", rate=16000, channels=1)) == (b"", 0)
    pcm_u8, dur_u8 = decode_wav_pcm(
        _build_wav(bytes([200] * 1600), rate=16000, channels=1, sampwidth=1)
    )
    assert dur_u8 == 100 and len(pcm_u8) == 3200 and pcm_rms(pcm_u8) > 10000.0
    s32 = (np.ones(800, dtype=np.int32) * (4000 * 65536)).tobytes()
    pcm_s32, dur_s32 = decode_wav_pcm(_build_wav(s32, rate=8000, channels=1, sampwidth=4))
    assert dur_s32 == 100 and len(pcm_s32) == 3200 and abs(pcm_rms(pcm_s32) - 4000.0) < 50.0
    assert resample_pcm_s16le(b"\x01", 8000, 16000) == b"\x01"
    assert resample_pcm_s16le(b"\x00\x00" * 10, 16000, 16000) == b"\x00\x00" * 10


def test_gtcrn_denoiser_stft_hop_framing_and_silero_config(monkeypatch, tmp_path) -> None:
    import sys
    from types import SimpleNamespace

    created_configs: list[object] = []
    vad_configs: list[object] = []

    class _FakeOnlineDenoiser:
        def __init__(self, cfg: object) -> None:
            created_configs.append(cfg)
            self._buf = 0
            self.resets = 0

        def __call__(self, samples: np.ndarray, sr: int) -> object:
            assert sr == 16000
            assert samples.shape == (320,)
            # Emulate GTCRN 512-sample STFT window with 256-sample hop ([0, 256, 256, 512, ...]).
            self._buf += samples.size
            hops = 0
            while self._buf >= 512:
                self._buf -= 256
                hops += 1
            out = np.full(hops * 256, float(samples[0]) * 0.5, dtype=np.float32)
            return SimpleNamespace(samples=out)

        def reset(self) -> None:
            self.resets += 1
            self._buf = 0

    class _FakeVadConfig:
        def __init__(self) -> None:
            self.silero_vad = SimpleNamespace(
                model="",
                threshold=0.0,
                min_silence_duration=0.0,
                min_speech_duration=0.0,
                max_speech_duration=0.0,
            )
            self.sample_rate = 0

    vad_resets = 0

    def _fake_vad(cfg: object, buffer_size_in_seconds: int = 60) -> object:
        assert buffer_size_in_seconds == 60
        vad_configs.append(cfg)

        def _reset() -> None:
            nonlocal vad_resets
            vad_resets += 1

        return SimpleNamespace(reset=_reset)

    fake_sherpa = SimpleNamespace(
        OfflineSpeechDenoiserGtcrnModelConfig=lambda model: SimpleNamespace(model=model),
        OfflineSpeechDenoiserModelConfig=lambda gtcrn, num_threads: SimpleNamespace(
            gtcrn=gtcrn, num_threads=num_threads
        ),
        OnlineSpeechDenoiserConfig=lambda model: SimpleNamespace(model=model),
        OnlineSpeechDenoiser=_FakeOnlineDenoiser,
        VadModelConfig=_FakeVadConfig,
        VoiceActivityDetector=_fake_vad,
    )
    monkeypatch.setitem(sys.modules, "sherpa_onnx", fake_sherpa)

    model_file = tmp_path / "gtcrn_simple.onnx"
    denoiser = GtcrnDenoiser(model_file)
    assert isinstance(denoiser, SpeechDenoiser)
    assert len(created_configs) == 1

    # Feed 10 consecutive 20 ms frames (including short frame padding): every output is 640 bytes.
    tone_frame = struct.pack("<320h", *([8000] * 320))
    outputs = [denoiser.denoise_frame(tone_frame) for _ in range(10)]
    assert all(len(f) == FRAME_BYTES for f in outputs)
    # After priming 512 bytes (16 ms), steady-state frames carry attenuated 4000 amplitude.
    assert abs(pcm_rms(outputs[-1]) - 4000.0) < 5.0
    assert len(denoiser.denoise_frame(b"\x10\x00" * 10)) == FRAME_BYTES

    denoiser.reset()
    assert len(denoiser._fifo) == GtcrnDenoiser._PRIME_BYTES

    svad = SileroVad(tmp_path / "silero_vad.onnx")
    assert len(vad_configs) == 1
    vcfg = vad_configs[0]
    assert vcfg.silero_vad.threshold == 0.55
    assert vcfg.silero_vad.min_speech_duration == 0.096
    assert vcfg.silero_vad.max_speech_duration == 20.0
    assert vcfg.sample_rate == 16000
    svad.reset()
    assert vad_resets == 1


def test_sherpa_speaker_verifier_extraction_and_verification(monkeypatch, tmp_path) -> None:
    import sys
    from types import SimpleNamespace

    import pytest

    from duq_voice.speech import SherpaSpeakerVerifier

    created_configs: list[object] = []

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

        def __init__(self, cfg: object) -> None:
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
