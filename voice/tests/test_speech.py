from __future__ import annotations

from duq_voice.speech import (
    Recognizer,
    Synthesizer,
    clean_tts_text,
    decode_ogg_opus,
    decode_opus_frame,
    encode_ogg_opus,
    encode_opus_frame,
    pcm_rms,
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
    assert ogg.count(b"OpusHead") == 1
    pcm_out, duration_ms = decode_ogg_opus(ogg)
    assert duration_ms >= 100
    assert len(pcm_out) >= 640 * 5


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
    assert pcm_rms(b"\x00\x00" * 320) == 0.0
    assert abs(pcm_rms(b"\xe8\x03" * 320) - 1000.0) < 0.1
