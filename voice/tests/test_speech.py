from __future__ import annotations

import struct

import numpy as np

from duq_voice.speech import (
    OggOpusWriter,
    Recognizer,
    SileroVad,
    SmartTurnDetector,
    Synthesizer,
    _ogg_crc,
    clean_tts_text,
    decode_ogg_opus,
    decode_opus_frame,
    encode_ogg_opus,
    encode_opus_frame,
    pcm_rms,
    pcm_to_opus_frames,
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


def test_smart_turn_detector_uses_072_threshold(monkeypatch) -> None:
    import math

    class _StubOrtSession:
        def __init__(self, logit: float) -> None:
            self._logit = logit

        def get_inputs(self) -> list[object]:
            return [type("_Inp", (), {"name": "input_features"})()]

        def run(self, _names: object, _feed: dict[str, object]) -> list[np.ndarray]:
            return [np.array([[self._logit]], dtype=np.float32)]

    monkeypatch.setattr(
        "duq_voice.speech._whisper_log_mel", lambda s: np.zeros((1, 80, 10), dtype=np.float32)
    )
    det = object.__new__(SmartTurnDetector)
    det._input_name = "input_features"
    det._threshold = 0.72
    det._session = _StubOrtSession(math.log(0.60 / 0.40))
    assert det.is_complete(b"\x01\x00" * 320) is False
    det._session = _StubOrtSession(math.log(0.75 / 0.25))
    assert det.is_complete(b"\x01\x00" * 320) is True
