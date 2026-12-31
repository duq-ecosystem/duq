from __future__ import annotations

import io
import struct
import wave

import numpy as np

from duq_voice.speech import (
    SAMPLE_RATE,
    GigaAmRecognizer,
    OggOpusWriter,
    PiperSynthesizer,
    Recognizer,
    SileroVad,
    SmartTurnDetector,
    Synthesizer,
    _ogg_crc,
    _whisper_log_mel,
    clean_tts_text,
    decode_ogg_opus,
    decode_opus_frame,
    decode_wav_pcm,
    encode_ogg_opus,
    encode_opus_frame,
    int_to_en_words,
    int_to_ru_words,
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

    decimals = split_clauses(
        "Остаток на счете равен 3,14 процента. И значение равно 2.718, всё верно."
    )
    assert decimals == [
        "Остаток на счете равен 3,14 процента.",
        "И значение равно 2.718,",
        "всё верно.",
    ]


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
    assert clean_tts_text("Сумма 1 000 000, цена 15\u00a0480 и 2026 500\n12\n345.") == (
        "Сумма 1000000, цена 15480 и 2026 500 12 345."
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


def test_silero_vad_config_and_reset(monkeypatch, tmp_path) -> None:
    import sys
    from types import SimpleNamespace

    vad_configs: list[object] = []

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
        VadModelConfig=_FakeVadConfig,
        VoiceActivityDetector=_fake_vad,
    )
    monkeypatch.setitem(sys.modules, "sherpa_onnx", fake_sherpa)

    svad = SileroVad(tmp_path / "silero_vad.onnx")
    assert len(vad_configs) == 1
    vcfg = vad_configs[0]
    assert vcfg.silero_vad.threshold == 0.55
    assert vcfg.silero_vad.min_speech_duration == 0.096
    assert vcfg.silero_vad.max_speech_duration == 20.0
    assert vcfg.sample_rate == 16000
    svad.reset()
    assert vad_resets == 1


def test_number_to_words_ru_and_en_boundaries() -> None:
    assert int_to_ru_words(0) == ["ноль"]
    assert int_to_ru_words(-1) == ["минус", "один"]
    assert int_to_ru_words(-12816) == [
        "минус",
        "двенадцать",
        "тысяч",
        "восемьсот",
        "шестнадцать",
    ]
    assert int_to_ru_words(9) == ["девять"]
    assert int_to_ru_words(10) == ["десять"]
    assert int_to_ru_words(19) == ["девятнадцать"]
    assert int_to_ru_words(20) == ["двадцать"]
    assert int_to_ru_words(21) == ["двадцать", "один"]
    assert int_to_ru_words(89) == ["восемьдесят", "девять"]
    assert int_to_ru_words(99) == ["девяносто", "девять"]
    assert int_to_ru_words(100) == ["сто"]
    assert int_to_ru_words(144) == ["сто", "сорок", "четыре"]
    assert int_to_ru_words(12816) == ["двенадцать", "тысяч", "восемьсот", "шестнадцать"]
    assert int_to_ru_words(1_000) == ["одна", "тысяча"]
    assert int_to_ru_words(2_000) == ["две", "тысячи"]
    assert int_to_ru_words(4_000) == ["четыре", "тысячи"]
    assert int_to_ru_words(5_000) == ["пять", "тысяч"]
    assert int_to_ru_words(11_000) == ["одиннадцать", "тысяч"]
    assert int_to_ru_words(20_000) == ["двадцать", "тысяч"]
    assert int_to_ru_words(21_000) == ["двадцать", "одна", "тысяча"]
    assert int_to_ru_words(22_000) == ["двадцать", "две", "тысячи"]
    assert int_to_ru_words(24_000) == ["двадцать", "четыре", "тысячи"]
    assert int_to_ru_words(25_000) == ["двадцать", "пять", "тысяч"]
    assert int_to_ru_words(1_000_005) == ["один", "миллион", "пять"]
    assert int_to_ru_words(2_003_004_005) == [
        "два",
        "миллиарда",
        "три",
        "миллиона",
        "четыре",
        "тысячи",
        "пять",
    ]
    assert int_to_ru_words(999_999_999_999)[:4] == [
        "девятьсот",
        "девяносто",
        "девять",
        "миллиардов",
    ]
    assert int_to_ru_words(1_000_000_000_000) == ["один"] + ["ноль"] * 12

    assert int_to_en_words(0) == ["zero"]
    assert int_to_en_words(-1) == ["minus", "one"]
    assert int_to_en_words(9) == ["nine"]
    assert int_to_en_words(10) == ["ten"]
    assert int_to_en_words(19) == ["nineteen"]
    assert int_to_en_words(20) == ["twenty"]
    assert int_to_en_words(21) == ["twenty", "one"]
    assert int_to_en_words(99) == ["ninety", "nine"]
    assert int_to_en_words(100) == ["one", "hundred"]
    assert int_to_en_words(144) == ["one", "hundred", "forty", "four"]
    assert int_to_en_words(89) == ["eighty", "nine"]
    assert int_to_en_words(12816) == ["twelve", "thousand", "eight", "hundred", "sixteen"]
    assert int_to_en_words(1_000_005) == ["one", "million", "five"]
    assert int_to_en_words(2_003_004_005) == [
        "two",
        "billion",
        "three",
        "million",
        "four",
        "thousand",
        "five",
    ]
    assert int_to_en_words(999_999_999_999)[:5] == [
        "nine",
        "hundred",
        "ninety",
        "nine",
        "billion",
    ]
    assert int_to_en_words(1_000_000_000_000) == ["one"] + ["zero"] * 12


def test_gigaam_recognizer_piper_synthesizer_and_whisper_log_mel_branches(
    monkeypatch, tmp_path
) -> None:
    import sys
    from types import SimpleNamespace

    # 1. _whisper_log_mel: < max_samples, == max_samples, and > max_samples (last 8s slice).
    max_samples = 8 * SAMPLE_RATE
    rng = np.random.default_rng(42)
    tail = rng.uniform(-0.5, 0.5, size=max_samples).astype(np.float32)
    prefix = np.ones(1600, dtype=np.float32) * 0.9
    mel_exact = _whisper_log_mel(tail)
    mel_over = _whisper_log_mel(np.concatenate([prefix, tail]))
    mel_short = _whisper_log_mel(tail[:3200])
    assert mel_exact.shape == (1, 80, 800) and mel_exact.dtype == np.float32
    assert mel_short.shape == (1, 80, 800) and np.isfinite(mel_short).all()
    assert np.allclose(mel_over, mel_exact, atol=1e-6)

    # 2. GigaAmRecognizer: empty PCM short-circuits; non-empty PCM feeds sherpa stream.
    created_kwargs: dict[str, object] = {}
    stream_calls: list[tuple[int, np.ndarray]] = []
    decoded_streams: list[object] = []

    class _StubStream:
        def __init__(self) -> None:
            self.result = SimpleNamespace(text="  Привет, мир!  ")

        def accept_waveform(self, rate: int, samples: np.ndarray) -> None:
            stream_calls.append((rate, samples))

    class _StubOfflineRecognizer:
        def create_stream(self) -> _StubStream:
            return _StubStream()

        def decode_stream(self, stream: object) -> None:
            decoded_streams.append(stream)

    def _from_transducer(**kwargs: object) -> _StubOfflineRecognizer:
        created_kwargs.update(kwargs)
        return _StubOfflineRecognizer()

    monkeypatch.setitem(
        sys.modules,
        "sherpa_onnx",
        SimpleNamespace(OfflineRecognizer=SimpleNamespace(from_transducer=_from_transducer)),
    )
    rec = GigaAmRecognizer(
        tmp_path / "enc.onnx",
        tmp_path / "dec.onnx",
        tmp_path / "join.onnx",
        tmp_path / "tokens.txt",
    )
    assert created_kwargs["sample_rate"] == SAMPLE_RATE
    assert rec.transcribe_pcm(b"") == ""
    assert stream_calls == []
    pcm_in = struct.pack("<2h", 16384, -16384)
    assert rec.transcribe_pcm(pcm_in) == "Привет, мир!"
    assert len(stream_calls) == 1 and len(decoded_streams) == 1
    assert stream_calls[0][0] == SAMPLE_RATE
    assert np.allclose(stream_calls[0][1], np.array([0.5, -0.5], dtype=np.float32))

    # 3. PiperSynthesizer: empty after clean_tts_text -> b""; non-16k rate resamples to 16 kHz.
    synth_inputs: list[str] = []
    raw_32k = (
        np.round(8000.0 * np.sin(2.0 * np.pi * 400.0 * np.arange(3200) / 32000.0))
        .astype(np.int16)
        .tobytes()
    )

    class _StubPiperVoice:
        def __init__(self, sample_rate: int) -> None:
            self.config = SimpleNamespace(sample_rate=sample_rate)

        def synthesize(self, cleaned: str) -> list[object]:
            synth_inputs.append(cleaned)
            mid = len(raw_32k) // 2
            return [
                SimpleNamespace(audio_int16_bytes=raw_32k[:mid]),
                SimpleNamespace(audio_int16_bytes=raw_32k[mid:]),
            ]

    monkeypatch.setitem(
        sys.modules,
        "piper_tts",
        SimpleNamespace(
            PiperVoice=SimpleNamespace(load=lambda _m, config_path=None: _StubPiperVoice(32000))
        ),
    )
    syn = PiperSynthesizer(tmp_path / "voice.onnx", tmp_path / "voice.onnx.json")
    assert syn.synthesize_pcm("   **`**   ") == b""
    assert synth_inputs == []
    pcm_16k = syn.synthesize_pcm("Привет **дуг**!")
    assert synth_inputs == ["Привет дуг!"]
    assert len(pcm_16k) == 1600 * 2  # 100 ms resampled from 32 kHz (3200 samples) to 16 kHz
    syn._voice = _StubPiperVoice(SAMPLE_RATE)
    assert syn.synthesize_pcm("Тест") == raw_32k
