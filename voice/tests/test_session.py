from __future__ import annotations

import asyncio
import logging

from duq_voice.gen.duq.voice.v1 import voice_pb2
from duq_voice.session import (
    BareVoiceSession,
    WakeArbiter,
    _barge_inflected_or_ordinal_matches,
)
from duq_voice.speech import encode_opus_frame, pcm_to_opus_frames
from tests.conftest import FakeClock, FakeRecognizer, FakeSynthesizer, FakeTurnDetector, FakeVad


async def _finish_play(
    session: BareVoiceSession, task: asyncio.Task[str], *, interrupted: bool
) -> str:
    if session._playing:
        session.cancel_playback()
        await task
        raise AssertionError("expected play_text to have finished before _finish_play")
    res = await task
    assert session.last_interrupted is interrupted
    return res


def test_barge_echo_window_and_inflection_boundaries() -> None:
    # 1. Exact boundary checks for _barge_inflected_or_ordinal_matches:
    assert _barge_inflected_or_ordinal_matches("стоп", {"стопор"}, {"6"}) is False
    assert _barge_inflected_or_ordinal_matches("2029", {"2026"}, {"2", "0", "6"}) is False
    assert _barge_inflected_or_ordinal_matches("шестого", set(), {"6"}) is True
    assert _barge_inflected_or_ordinal_matches("шестому", set(), {"6"}) is True
    assert _barge_inflected_or_ordinal_matches("нулевыми", set(), {"0"}) is True  # len 8 <= 5+4
    assert _barge_inflected_or_ordinal_matches("шестымих", set(), {"6"}) is True  # len 8 == 4+4
    assert _barge_inflected_or_ordinal_matches("шестизнак", set(), {"6"}) is False  # len 9 > 4+4
    assert _barge_inflected_or_ordinal_matches("седьмого", set(), {"6"}) is False
    assert _barge_inflected_or_ordinal_matches("гол", {"году"}, set()) is False  # len < 4
    assert _barge_inflected_or_ordinal_matches("стол", {"стоит"}, set()) is False  # "сто" guard
    assert _barge_inflected_or_ordinal_matches("года", {"году"}, set()) is True  # 4 vs 4
    assert _barge_inflected_or_ordinal_matches("годов", {"году"}, set()) is True  # 5 vs 4
    assert _barge_inflected_or_ordinal_matches("рубля", {"рублей"}, set()) is True  # 5 vs 6
    assert _barge_inflected_or_ordinal_matches("рублей", {"рубля"}, set()) is True  # 6 vs 5
    assert _barge_inflected_or_ordinal_matches("счите", {"счете"}, set()) is True  # 5 vs 5 mid-sub
    assert _barge_inflected_or_ordinal_matches("рано", {"равно"}, set()) is True  # 4 vs 5 mid-del
    assert _barge_inflected_or_ordinal_matches("рухлей", {"рублей"}, set()) is False  # 6 > 5
    assert _barge_inflected_or_ordinal_matches("свите", {"счете"}, set()) is False  # [:2] mismatch
    assert _barge_inflected_or_ordinal_matches("счиле", {"счете"}, set()) is False  # [-2:] mismatch
    assert _barge_inflected_or_ordinal_matches("година", {"году"}, set()) is False  # |6-4| == 2 > 1
    assert _barge_inflected_or_ordinal_matches("дама", {"дам"}, set()) is False  # rw len 3 < 4
    assert _barge_inflected_or_ordinal_matches("почта", {"году"}, set()) is False
    assert _barge_inflected_or_ordinal_matches("годосто", {"году", "стоимость"}, set()) is True
    assert _barge_inflected_or_ordinal_matches("годесто", {"году", "стоимость"}, set()) is True
    assert _barge_inflected_or_ordinal_matches("годстои", {"году", "стоимость"}, set()) is True
    assert _barge_inflected_or_ordinal_matches("годост", {"году", "стоимость"}, set()) is False
    assert _barge_inflected_or_ordinal_matches("годоое", {"году", "стоимость"}, set()) is False
    assert _barge_inflected_or_ordinal_matches("домастои", {"дом", "стоимость"}, set()) is False
    assert _barge_inflected_or_ordinal_matches("почстои", {"году", "стоимость"}, set()) is False
    assert _barge_inflected_or_ordinal_matches("годопочта", {"году", "стоимость"}, set()) is False

    # 2. Exact boundary checks for _is_barge_echo_window:
    session = BareVoiceSession(
        node="laptop",
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(),
        vad=FakeVad(),
        turn_detector=FakeTurnDetector(),
    )
    assert session._barge_pending_since_windows == 0
    session._barge_pending_since_windows = 5
    session._reset_barge_probe()
    assert session._barge_pending_since_windows == 0
    session._current_play_text = "..."
    session._barge_pending_since_windows = 9
    assert session._is_barge_echo_window("привет", 0.21) is False
    assert session._barge_pending_since_windows == 0

    session._current_play_text = (
        "\u0412 2026 году стоимость составила 15 480 рублей, "
        "\u0430 остаток на счете равен 3,14 процента."
    )
    session._barge_pending_since_windows = 9
    assert session._is_barge_echo_window("   ", 0.21) is True
    assert session._barge_pending_since_windows == 0

    assert session._is_barge_echo_window("\u0430 \u044f", 0.21) is False
    session._barge_pending_since_windows = 9
    assert session._is_barge_echo_window("2026 года", 0.0) is True
    assert session._barge_pending_since_windows == 0
    assert session._is_barge_echo_window("26 годов", 0.21) is True
    assert session._is_barge_echo_window("26 годов 1000", 0.21) is True
    assert session._is_barge_echo_window("двадцать шестого", 0.0) is True
    assert session._is_barge_echo_window("первого четвертого пятого восьмого", 0.0) is True
    assert session._is_barge_echo_window("сотого", 0.0) is True
    assert session._is_barge_echo_window("седьмого", 0.21) is False
    assert session._is_barge_echo_window("шестизначного", 0.21) is False
    assert session._is_barge_echo_window("6 годостоимость составила", 0.0) is True
    assert session._is_barge_echo_window("Тысячи двадцать шесть от годостои", 0.21) is True
    assert session._is_barge_echo_window("\u041d\u0430 счете равен 31 4", 0.0) is True

    # Score band boundaries for 1-miss (0.0 < score < 0.42) and non-adjacent 2-miss (< 0.35):
    assert session._is_barge_echo_window("Остаток носите равен", 0.41) is True
    assert session._is_barge_echo_window("Остаток носите равен", 0.42) is False
    assert session._is_barge_echo_window("Остаток носите равен", 0.0) is False
    assert session._is_barge_echo_window("Остаток на почта погода", 0.41) is False
    assert session._is_barge_echo_window("Остаток на почта счете", 0.41) is True  # 4 toks, idx-2
    assert session._is_barge_echo_window("Остаток почта погода счете", 0.41) is False  # 4 toks, 2
    assert session._is_barge_echo_window("Остаток стоп на счете", 0.21) is False
    assert session._is_barge_echo_window("Остаток 999 на счете", 0.21) is False
    assert session._is_barge_echo_window("Остаток на счете 999", 0.21) is False
    assert session._is_barge_echo_window("Остаток на счете стоп", 0.21) is False
    session._barge_pending_since_windows = 9
    assert session._is_barge_echo_window("Остаток на счете + 5", 0.21) is False
    assert session._barge_pending_since_windows == 0
    assert session._is_barge_echo_window("Остаток ради на трилла счете", 0.34) is True  # non-adj 2
    assert session._is_barge_echo_window("Остаток ради на трилла счете", 0.35) is False
    assert session._is_barge_echo_window("Остаток ради на трилла счете", 0.0) is False
    assert session._is_barge_echo_window("Остаток ради трилла на счете", 0.34) is False  # adj 2!
    assert session._is_barge_echo_window("Остаток ради на трилла окно", 0.34) is False  # tail 2!
    assert session._is_barge_echo_window("Остаток ради трилла окно счете", 0.34) is False  # 3 miss
    assert session._is_barge_echo_window("Стоп!", 0.21) is False
    assert session._is_barge_echo_window("Стой!", 0.21) is False
    assert session._is_barge_echo_window("Стойте!", 0.21) is False
    assert session._is_barge_echo_window("почта", 0.21) is False  # 1-tok untrimmed -> immediate

    # Retained 1.5s echo prefix + non-command user barge-in phrases (Carbon review P1 regressions):
    for trailing_barge, sc in (
        ("стоимость составила 15 480 рублей открой почту", 0.40),
        ("стоимость составила 15 480 рублей не надо", 0.40),
        ("стоимость составила 15 480 рублей включи музыку", 0.30),
        ("стоимость составила 15 480 рублей открой пожалуйста браузер", 0.30),
        ("стоимость составила 15 480 рублей не надо спасибо", 0.30),
        ("стоимость составила 15 480 рублей какая сейчас погода", 0.30),
    ):
        session._barge_silence_frames = 0
        assert session._is_barge_echo_window(trailing_barge, sc) is False
        session._barge_silence_frames = 3
        assert session._is_barge_echo_window(trailing_barge, sc) is False
    session._barge_silence_frames = 3
    assert (
        session._is_barge_echo_window(
            "стоимость составила 15 480 рублей \u0430 \u0432 долларах", 0.40
        )
        is False
    )

    # Right-edge in-flight deferral (2..3 tokens starting with echo or short onset + echo):
    session._barge_silence_frames = 0
    session._speech_windows = 0
    assert session._is_barge_echo_window("остаток наша", 0.21) is True
    assert session._barge_pending_since_windows == 1  # max(1, 0) == 1
    session._barge_pending_since_windows = 0
    session._speech_windows = 36
    assert session._is_barge_echo_window("рен остаток", 0.21) is True  # len<=3 onset + echo
    assert session._is_barge_echo_window("почт остаток", 0.21) is False  # len 4 onset -> no!
    session._barge_pending_since_windows = 0
    assert session._is_barge_echo_window("остаток почта погода", 0.21) is True  # len == 3 deferred
    assert session._barge_pending_since_windows == 36
    assert session._is_barge_echo_window("остаток почта погода окно", 0.21) is False  # len 4 -> no!
    assert session._barge_pending_since_windows == 0
    assert session._is_barge_echo_window("остаток стоп погода", 0.21) is False  # command -> no!
    assert session._is_barge_echo_window("остаток наша", 0.35) is False  # >= 0.35 -> no deferral!
    assert session._is_barge_echo_window("остаток наша", 0.0) is False  # 0.0 -> no deferral!
    assert session._is_barge_echo_window("остаток наша", 0.21) is True
    assert session._barge_pending_since_windows == 36
    session._speech_windows = 51  # 51 - 36 == 15 < 16 -> still deferred!
    assert session._is_barge_echo_window("остаток наша", 0.21) is True
    session._speech_windows = 52  # 52 - 36 == 16 -> expires!
    assert session._is_barge_echo_window("остаток наша", 0.21) is False
    assert session._barge_pending_since_windows == 0

    # Silence == 2 still defers right-edge cuts; silence == 3 disables all right-edge cuts:
    session._barge_silence_frames = 2
    session._speech_windows = 40
    assert session._is_barge_echo_window("остаток наша", 0.21) is True
    assert session._is_barge_echo_window("остаток на наша", 0.21) is True
    assert session._barge_pending_since_windows == 40
    session._barge_silence_frames = 3
    assert session._is_barge_echo_window("остаток наша", 0.21) is False
    assert session._is_barge_echo_window("остаток на наша", 0.21) is False
    assert session._barge_pending_since_windows == 0

    # Left-trim + right-cut combinations:
    session._barge_silence_frames = 0
    session._barge_echo_trimmed = True
    session._speech_windows = 80
    session._barge_pending_since_windows = 9
    assert session._is_barge_echo_window("пере 2026 года", 0.0) is True  # left-trim span_is_echo
    assert session._barge_pending_since_windows == 0
    assert session._is_barge_echo_window("стоп 2026 года", 0.0) is False  # command at toks[0]!
    assert session._is_barge_echo_window("пере остаток наша", 0.21) is True  # len 3 -> eff len 2!
    assert session._is_barge_echo_window("пере остаток на наша", 0.40) is True  # eff = toks[1:]
    assert session._is_barge_echo_window("стоп остаток на наша", 0.40) is False  # toks[0] cmd!
    assert session._is_barge_echo_window("пере почта погода", 0.21) is False  # toks[1:2] not echo!
    assert session._is_barge_echo_window("конце", 0.21) is True  # 1-tok trimmed deferred!
    assert session._barge_pending_since_windows == 80
    session._speech_windows = 96
    assert session._is_barge_echo_window("конце", 0.21) is False
    assert session._is_barge_echo_window("стоп", 0.21) is False

    # Space-separated digits ("1 000 000" -> raw "1", "000" + coalesced "1000000"):
    session._barge_echo_trimmed = False
    session._current_play_text = "Сумма 1 000 000 рублей."
    assert session._is_barge_echo_window("Сумма один ноль ноль ноль", 0.0) is True
    assert session._is_barge_echo_window("Сумма 1 млн.", 0.0) is True
    assert session._is_barge_echo_window("Сумма 1 млрд.", 0.0) is False
    assert session._is_barge_echo_window("Равен один ноль ноль ноль", 0.0) is False
    assert session._is_barge_echo_window("миллиарда", 0.0) is False
    session._current_play_text = "Бюджет 2 000 000 000 рублей."
    assert session._is_barge_echo_window("Бюджет 1 млрд.", 0.0) is True
    session._current_play_text = "\u0412 2026 году стоимость составила 15 480 рублей."
    assert session._is_barge_echo_window("1026.", 0.21) is True
    assert session._is_barge_echo_window("1 тыс.", 0.21) is True
    session._barge_silence_frames = 0
    assert session._is_barge_echo_window("Стоимость составила 15 40.", 0.21) is True
    assert session._is_barge_echo_window("Стоимость составила 40.", 0.21) is False
    assert session._is_barge_echo_window("Тысяч 100.", 0.25) is False
    assert session._is_barge_echo_window("Стоимость составила 15 99.", 0.21) is False
    session._barge_silence_frames = 3
    assert session._is_barge_echo_window("Стоимость составила 15 40.", 0.21) is False
    session._barge_silence_frames = 0
    session._current_play_text = "Стоимость четыреста восемьдесят рублей."
    assert session._is_barge_echo_window("Стоимость восемьдесят 408", 0.21) is True
    assert session._is_barge_echo_window("Стоимость восемьдесят 999", 0.21) is False
    assert (
        session._is_echo_or_empty("остаток на счете равно", "Остаток на счете равен 3,14.") is True
    )
    assert session._is_echo_or_empty("значение равен пяти", "Значение равно пяти.") is True
    assert session._is_echo_or_empty("равно", "Стоимость пять рублей.") is False
    session._current_play_text = (
        "\u0412 2026 году стоимость составила 15 480 рублей, "
        "\u0430 остаток на счете равен 3,14 процента."
    )
    assert session._is_barge_echo_window("\u041d\u0430 счите рано трилла 1 4.", 0.211) is True


async def test_evaluate_barge_in_rolling_window_gates() -> None:
    rec = FakeRecognizer(default_text="открой почту сейчас")
    score_box: list[tuple[bool, float]] = [(True, 0.34)]
    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=FakeSynthesizer(),
        vad=FakeVad(default_speech=True),
        turn_detector=FakeTurnDetector(),
        verify_barge_speaker=lambda _pcm: score_box[0],
    )
    loud_pcm = (2500).to_bytes(2, "little", signed=True) * 320
    session._opus_decoder.decode = lambda _f: loud_pcm  # type: ignore[method-assign]

    # 1. Below 22400 B (22399 B) with 0.0 < score < 0.35 and silence == 2 -> deferred (no STT):
    session._playing = True
    session._current_play_text = "Стоимость составила 15 480 рублей."
    session._speech_pcm = bytearray(b"\x01" * 22399)
    session._barge_silence_frames = 2
    await session._evaluate_barge_in()
    assert len(rec.calls) == 0
    assert session._playing is True

    # 2. Exact silence == 3 at < 22400 B runs STT immediately and commits barge-in:
    session._barge_silence_frames = 3
    await session._evaluate_barge_in()
    assert len(rec.calls) == 1
    assert session._playing is False

    # 3. Exact 22400 B at score == 0.34 and silence == 0 runs STT immediately:
    session.reset_utterance()
    session._playing = True
    session._current_play_text = "Стоимость составила 15 480 рублей."
    session._speech_pcm = bytearray(b"\x01" * 22400)
    session._barge_silence_frames = 0
    await session._evaluate_barge_in()
    assert len(rec.calls) == 2
    assert session._playing is False

    # 4. Exact score == 0.35 and score == 0.0 at 12800 B (< 22400 B) and silence == 0 are NOT gated:
    for boundary_score in (0.35, 0.0):
        session.reset_utterance()
        score_box[0] = (True, boundary_score)
        session._playing = True
        session._current_play_text = "Стоимость составила 15 480 рублей."
        session._speech_pcm = bytearray(b"\x01" * 12800)
        session._barge_silence_frames = 0
        await session._evaluate_barge_in()
        assert session._playing is False

    # 5. Echo trim boundary: exact 48000 B leaves _barge_echo_trimmed False; 48001 B trims:
    session.reset_utterance()
    rec.default_text = "Стоимость составила 15 480"
    score_box[0] = (True, 0.21)
    session._playing = True
    session._current_play_text = "Стоимость составила 15 480 рублей."
    session._speech_pcm = bytearray(b"\x02" * 48000)
    await session._evaluate_barge_in()
    assert session._playing is True
    assert len(session._speech_pcm) == 48000
    assert session._barge_echo_trimmed is False

    session._speech_pcm = bytearray(b"\x03" + b"\x04" * 48000)
    await session._evaluate_barge_in()
    assert session._playing is True
    assert len(session._speech_pcm) == 48000
    assert session._speech_pcm[0] == 4  # dropped leading byte, retained trailing 48000 B!
    assert session._barge_echo_trimmed is True

    # 6. on_audio_up silence == 3 flush when len >= 22400 and _speech_windows == _last_barge_probe
    #    ONLY because _barge_pending_since_windows > 0:
    session.reset_utterance()
    rec.default_text = "стоимость наша"
    session._playing = True
    session._current_play_text = "Стоимость составила 15 480 рублей."
    session._speech_windows = 36
    session._last_barge_probe_windows = 36
    session._speech_pcm = bytearray(loud_pcm * 36)  # 23040 B >= 22400!
    session._barge_pending_since_windows = 1
    session._vad.default_speech = False  # type: ignore[attr-defined]
    for i in range(2):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=session.epoch, seq=1 + i, opus_frame=b"f")
        )
    assert session._playing is True  # silence == 2 -> still waiting
    await session.on_audio_up(
        voice_pb2.AudioUp(node="laptop", epoch=session.epoch, seq=3, opus_frame=b"f")
    )
    assert session._playing is False  # silence == 3 flushed pending right-edge deferral!

    # When already probed (_speech_windows == _last_barge_probe == 35), len == 22400 after 3
    # silence frames (32 * 640 + 3 * 640 == 22400), and pending == 0 -> no redundant re-probe:
    session.reset_utterance()
    calls_before = len(rec.calls)
    session._playing = True
    session._speech_windows = 35
    session._last_barge_probe_windows = 35
    session._speech_pcm = bytearray(loud_pcm * 32)  # + 3 silence frames -> exact 22400 B!
    session._barge_pending_since_windows = 0
    for i in range(3):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=session.epoch, seq=10 + i, opus_frame=b"f")
        )
    assert len(rec.calls) == calls_before
    assert session._playing is True


async def test_cough_100ms_does_not_abort_playback() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="")  # 0 recognized words -> cough/noise
    syn = FakeSynthesizer(frames_per_call=40)
    vad = FakeVad()
    turn = FakeTurnDetector(complete=True)
    canceled: list[str] = []

    async def on_cancel(played_text: str) -> None:
        canceled.append(played_text)

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_barge_in_cancel=on_cancel,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Длинная фраза для теста кашля.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    # Inject 8 speech windows (160 ms -> CONTROL_HOLD) followed by silence
    silence_frame = encode_opus_frame(b"\x00\x00" * 320)
    for _ in range(8):
        vad.speech_flags.append(True)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=1, opus_frame=silence_frame, ack_down_seq=len(down_events)
            )
        )
        await clock.advance(20)

    # Cough stops before 240 ms -> silence frames
    for _ in range(3):
        vad.speech_flags.append(False)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=2, opus_frame=silence_frame, ack_down_seq=len(down_events)
            )
        )
        await clock.advance(32)

    # Advance clock so all 40 frames finish pacing
    for _ in range(100):
        if play_task.done():
            break
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=3, opus_frame=silence_frame, ack_down_seq=40
            )
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)

    await play_task

    controls = [e.control for e in down_events if e.control != voice_pb2.CONTROL_UNSPECIFIED]
    assert controls == []
    assert session.epoch == 1
    assert session.last_interrupted is False
    assert canceled == []
    audio_frames = [e for e in down_events if e.opus_frame]
    assert len(audio_frames) == 40


async def test_real_250ms_speech_triggers_barge_in_with_exact_played_text() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="стой")
    syn = FakeSynthesizer(frames_per_call=20)  # 20 frames per clause
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=True)
    canceled_played: list[str] = []

    async def on_cancel(played_text: str) -> None:
        canceled_played.append(played_text)

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_barge_in_cancel=on_cancel,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Первая фраза. Вторая фраза.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)
    await clock.advance(40)

    # Client acked seq inside first clause (e.g. seq=10 out of 20 frames in clause 1)
    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    for i in range(18):  # 18 * 20 ms = 360 ms voiced window
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=speech_frame, ack_down_seq=10
            )
        )
        await clock.advance(20)

    await play_task

    assert session.epoch == 2
    assert session.last_interrupted is True
    clear_events = [e for e in down_events if e.control == voice_pb2.CONTROL_CLEAR]
    assert len(clear_events) == 1
    clear_idx = down_events.index(clear_events[0])
    # Zero zombie frames from epoch=1 after CONTROL_CLEAR
    assert all(e.epoch != 1 for e in down_events[clear_idx + 1 :] if e.opus_frame)
    assert canceled_played == ["Первая фраза."]

    # Subsequent clean play_text resets last_interrupted to False
    down_events.clear()
    play_task2 = asyncio.create_task(
        session.play_text("Новая фраза для проверки.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)
    for _ in range(100):
        if play_task2.done():
            break
        await session.on_audio_up(
            voice_pb2.AudioUp(node="desk", epoch=2, seq=10, ack_down_seq=session.sent_seq)
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)
    await play_task2
    assert session.last_interrupted is False


async def test_wake_arbiter_picks_highest_score_and_clears_losers() -> None:
    clock = FakeClock()
    arbiter = WakeArbiter(
        arbitration_ms=150,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )
    cleared_nodes: list[str] = []

    async def on_clear(node: str) -> None:
        cleared_nodes.append(node)

    task1 = asyncio.create_task(arbiter.submit("kitchen", 0.72, on_clear))
    await asyncio.sleep(0)
    await asyncio.sleep(0)
    await clock.advance(80)
    task2 = asyncio.create_task(arbiter.submit("desk", 0.91, on_clear))
    await asyncio.sleep(0)
    await clock.advance(100)

    winner1 = await task1
    winner2 = await task2
    assert winner1 == "desk"
    assert winner2 == "desk"
    assert cleared_nodes == ["kitchen"]


async def test_barge_in_immediately_clears_playing_for_subsequent_audio_up() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="привет")
    syn = FakeSynthesizer(frames_per_call=20)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=True)
    utterances: list[str] = []

    async def on_utt(text: str) -> str:
        utterances.append(text)
        return ""

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_user_utterance=on_utt,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Длинная фраза для теста.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    for i in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=speech_frame, ack_down_seq=1
            )
        )
        await clock.advance(20)

    # Even BEFORE play_task wakes from sleep(0.02), _playing must already be False
    # so subsequent silence/speech frames go into _utt_pcm cleanly.
    assert session._playing is False
    assert session._utt_active is True

    for i in range(35):
        vad.speech_flags.append(False)
        await session.on_audio_up(
            voice_pb2.AudioUp(node="desk", epoch=2, seq=20 + i, opus_frame=speech_frame)
        )
        await clock.advance(20)

    await play_task
    await asyncio.sleep(0)
    assert utterances == ["привет"]


async def test_session_reuses_stateful_opus_decoder_and_resets() -> None:
    session = BareVoiceSession(
        node="desk",
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(),
        vad=FakeVad(default_speech=False),
        turn_detector=FakeTurnDetector(complete=False),
    )
    frame = encode_opus_frame(b"\x01\x00" * 320)
    await session.on_audio_up(voice_pb2.AudioUp(node="desk", epoch=1, seq=1, opus_frame=frame))
    first_decoder = session._opus_decoder._decoder
    assert first_decoder is not None

    await session.on_audio_up(voice_pb2.AudioUp(node="desk", epoch=1, seq=2, opus_frame=frame))
    assert session._opus_decoder._decoder is first_decoder

    session.reset_utterance()
    assert session._opus_decoder._decoder is None

    await session.on_audio_up(voice_pb2.AudioUp(node="desk", epoch=1, seq=3, opus_frame=frame))
    assert session._opus_decoder._decoder is not None
    assert session._opus_decoder._decoder is not first_decoder


async def test_play_text_after_barge_in_with_unacked_frames_does_not_deadlock() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="стой")
    syn = FakeSynthesizer(frames_per_call=30)  # 600 ms > 400 ms rtt_margin_ms
    vad = FakeVad(default_speech=False)
    turn = FakeTurnDetector(complete=True)

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play1 = asyncio.create_task(
        session.play_text("Очень длинная фраза для проверки зависания очереди.", down_events.append)
    )
    for _ in range(200):
        if sum(1 for e in down_events if e.opus_frame) >= 21:
            break
        await clock.advance(20)
        await asyncio.sleep(0.001)

    # Trigger barge-in while >20 frames remain un-ACKed (ack_down_seq=2)
    vad.default_speech = True
    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    for i in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=speech_frame, ack_down_seq=2
            )
        )
        await clock.advance(20)
    await play1
    assert session.last_interrupted is True

    # Next play_text must NOT deadlock even without pre-sending higher ack_down_seq
    down2: list[voice_pb2.AudioDown] = []
    play2 = asyncio.create_task(session.play_text("Следующий ответ Дака.", down2.append))
    for _ in range(200):
        if sum(1 for e in down2 if e.opus_frame) >= 1:
            break
        await asyncio.sleep(0.001)
    assert any(e.opus_frame for e in down2)
    for _ in range(100):
        if play2.done():
            break
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk",
                epoch=session.epoch,
                seq=50,
                ack_down_seq=session.sent_seq,
            )
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)
    await play2
    assert sum(1 for e in down2 if e.opus_frame) == 30


async def test_speaker_self_echo_during_playback_resumes_instead_of_barge_in() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="Всё отлично,")
    syn = FakeSynthesizer(frames_per_call=20)
    vad = FakeVad(default_speech=False)
    turn = FakeTurnDetector(complete=True)
    canceled: list[str] = []

    async def on_cancel(played_text: str) -> None:
        canceled.append(played_text)

    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_barge_in_cancel=on_cancel,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Всё отлично, чувствую себя бодро!", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    vad.default_speech = True
    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    for i in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=1,
                seq=i + 1,
                opus_frame=speech_frame,
                ack_down_seq=len(down_events),
            )
        )
        await clock.advance(20)

    vad.default_speech = False
    for _ in range(100):
        if play_task.done():
            break
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=50, ack_down_seq=session.sent_seq)
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)
    await play_task

    controls = [e.control for e in down_events if e.control != voice_pb2.CONTROL_UNSPECIFIED]
    assert controls == []
    assert session.last_interrupted is False


async def test_sustained_noise_with_empty_transcription_resumes_playback() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="")
    syn = FakeSynthesizer(frames_per_call=20)
    vad = FakeVad(default_speech=False)
    turn = FakeTurnDetector(complete=True)

    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Длинный ответ без прерывания.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    vad.default_speech = True
    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    for i in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=1,
                seq=i + 1,
                opus_frame=speech_frame,
                ack_down_seq=len(down_events),
            )
        )
        await clock.advance(20)

    vad.default_speech = False
    for _ in range(100):
        if play_task.done():
            break
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=50, ack_down_seq=session.sent_seq)
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)
    await play_task

    controls = [e.control for e in down_events if e.control != voice_pb2.CONTROL_UNSPECIFIED]
    assert controls == []
    assert session.last_interrupted is False


async def test_barge_in_min_rms_ignores_low_energy_post_aec_echo_and_accepts_loud_human() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="Спасибо.")
    syn = FakeSynthesizer(frames_per_call=60)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=True)

    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
        barge_in_min_rms=850.0,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Очень длинный ответ ассистента.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    # Low-energy residual AEC echo (~300 RMS, 500 Hz) must NOT even hold playback
    echo_frame = encode_opus_frame((b"\x2c\x01" * 16 + b"\xd4\xfe" * 16) * 10)
    for i in range(20):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=1,
                seq=i + 1,
                opus_frame=echo_frame,
                ack_down_seq=len(down_events),
            )
        )
        await clock.advance(20)
    assert not any(
        e.control in (voice_pb2.CONTROL_HOLD, voice_pb2.CONTROL_CLEAR) for e in down_events
    )

    # Loud human speech (~2000 RMS, 500 Hz) triggers barge-in cleanly
    rec.default_text = "стой"
    loud_frame = encode_opus_frame((b"\xd0\x07" * 16 + b"\x30\xf8" * 16) * 10)
    for i in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=1,
                seq=30 + i,
                opus_frame=loud_frame,
                ack_down_seq=len(down_events),
            )
        )
        await clock.advance(20)
    await play_task
    assert session.last_interrupted is True
    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down_events)


async def test_utterance_inactivity_watchdog_flushes_when_client_stops_streaming() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="И третья реплика.")
    syn = FakeSynthesizer(frames_per_call=3)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=False)
    utterances: list[str] = []

    async def on_utt(text: str) -> None:
        utterances.append(text)

    down_events: list[voice_pb2.AudioDown] = []
    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_user_utterance=on_utt,
        emit_fn=down_events.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )

    speech_frame = encode_opus_frame(b"\x01\x00" * 320)
    for i in range(3):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=i + 1, opus_frame=speech_frame)
        )
        await clock.advance(20)
    assert session._utt_active is True

    # Client stops sending frames (e.g. StopListen clicked) -> 1200 ms watchdog flushes!
    await clock.advance(1300)
    for _ in range(200):
        if utterances and not session._utt_active:
            break
        await asyncio.sleep(0.005)
    assert session._utt_active is False
    assert utterances == ["И третья реплика."]
    assert any(
        e.HasField("hud")
        and e.hud.phase == voice_pb2.HUD_PHASE_THINKING
        and e.hud.user_text == "И третья реплика."
        for e in down_events
    )


async def test_prefix_echo_during_playback_resumes_instead_of_barge_in() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="Привет, Дени")
    syn = FakeSynthesizer(frames_per_call=20)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=True)

    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Привет, Денис! Рад слышать.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    for i in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=1,
                seq=i + 1,
                opus_frame=speech_frame,
                ack_down_seq=len(down_events),
            )
        )
        await clock.advance(20)

    vad.default_speech = False
    for _ in range(100):
        if play_task.done():
            break
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=50, ack_down_seq=session.sent_seq)
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)
    await play_task

    controls = [e.control for e in down_events if e.control != voice_pb2.CONTROL_UNSPECIFIED]
    assert controls == []
    assert session.last_interrupted is False


async def test_echo_filter_and_utterance_boundaries() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(responses=["", "вторая реплика", "третья"])
    syn = FakeSynthesizer(frames_per_call=5)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=False)
    utterances: list[str] = []
    first_turn_started = asyncio.Event()
    release_first_turn = asyncio.Event()
    first_cancelled = False

    async def on_utt(text: str) -> None:
        nonlocal first_cancelled
        utterances.append(text)
        if text == "вторая реплика":
            first_turn_started.set()
            try:
                await release_first_turn.wait()
            except asyncio.CancelledError:
                first_cancelled = True
                raise

    down_events: list[voice_pb2.AudioDown] = []
    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_user_utterance=on_utt,
        emit_fn=down_events.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )

    # _is_echo_or_empty edge cases (2-char exact vs >=3-char prefix vs 5-char stem + ref_text)
    assert session._is_echo_or_empty("да") is False  # _current_play_text == ""
    session._current_play_text = "Привет, Денис! Рад слышать."
    assert session._is_echo_or_empty("") is True
    assert session._is_echo_or_empty("я") is True
    assert session._is_echo_or_empty("да") is False
    assert session._is_echo_or_empty("прив дени") is True
    assert session._is_echo_or_empty("денис сл") is False  # 2-char "сл" < 3 does not prefix-match!
    assert session._is_echo_or_empty("денис слы") is True  # 3-char "слы" >= 3 prefix-matches!
    assert session._is_echo_or_empty("я прив") is True
    assert session._is_echo_or_empty("приветствуйте") is True
    assert session._is_echo_or_empty("радость слышать") is True  # 3-char "рад" prefix-matches!
    assert session._is_echo_or_empty("стоп хватит") is False
    assert session._is_echo_or_empty("давай проверить", "Да, давай проверим") is True
    assert session._is_echo_or_empty("давай проврить", "Да, давай проверим") is False
    session._current_play_text = "Да ок"
    assert session._is_echo_or_empty("да ок") is True
    assert session._is_echo_or_empty("давай ок") is False  # 2-char "да" < 3 does not match "давай"!
    session._current_play_text = ""

    # Number, numeral, decimal, year, gender, and math symbol echo normalization edge cases:
    assert session._is_echo_or_empty("привет", "...") is False
    assert session._is_echo_or_empty("я и", "Это я и он") is True
    assert session._is_echo_or_empty("д ж", "Это я и он") is False
    assert session._is_echo_or_empty("+", "+") is True
    assert session._is_echo_or_empty("плюс", "+") is True
    assert session._is_echo_or_empty("+", "Привет") is False
    assert (
        session._is_echo_or_empty(
            "Я открыл калькулятор и посчитал: 144 умножить на 89 — результат равен 12 816.",
            "Я открыл калькулятор и посчитал 144 умножить на 89. Результат равен 12816.",
        )
        is True
    )
    assert session._is_echo_or_empty("12 816", "Результат равен 12816.") is True
    assert session._is_echo_or_empty("12", "Результат равен 12816.") is True
    assert session._is_echo_or_empty("816", "Результат равен 12816.") is True
    assert session._is_echo_or_empty("код 128", "Результат 12816, это код") is True
    assert session._is_echo_or_empty("код 28", "Результат 12816, это код") is True
    assert session._is_echo_or_empty("код 99", "Результат 12816, это код") is False
    assert session._is_echo_or_empty("125", "Для тебя 12 сообщений") is False
    assert (
        session._is_echo_or_empty(
            "двенадцать тысяч восемьсот шестнадцать",
            "Результат равен 12816.",
        )
        is True
    )
    assert (
        session._is_echo_or_empty(
            "двенадцать тысяч восемьсот шесть",
            "Результат равен 12816.",
        )
        is True
    )
    assert session._is_echo_or_empty("пять", "15") is True
    assert session._is_echo_or_empty("семь", "17") is True
    assert session._is_echo_or_empty("семь", "18") is False
    assert session._is_echo_or_empty("12 008", "Результат равен 12816.") is True
    assert session._is_echo_or_empty("140", "Посчитал 144.") is True
    assert (
        session._is_echo_or_empty(
            "12 816",
            "Результат равен двенадцать тысяч восемьсот шестнадцать.",
        )
        is True
    )
    assert (
        session._is_echo_or_empty(
            "12 816",
            "Result equals twelve thousand eight hundred sixteen.",
        )
        is True
    )
    assert (
        session._is_echo_or_empty(
            "144 умножить на 89 равно 12 816",
            "144 * 89 = 12816",
        )
        is True
    )
    assert (
        session._is_echo_or_empty(
            "144 * 89 = 12 816",
            "Сто сорок четыре умножить на восемьдесят девять "
            "будет двенадцать тысяч восемьсот шестнадцать",
        )
        is True
    )
    assert session._is_echo_or_empty("2 + 3 = 5", "Два плюс три равно пять") is True
    assert session._is_echo_or_empty("10 / 2 = 5", "Десять разделить на два равно пять") is True
    assert session._is_echo_or_empty("50%", "Пятьдесят процентов") is True
    assert session._is_echo_or_empty("пятьдесят процентов", "Скидка 50%") is True
    assert session._is_echo_or_empty("-15 градусов", "Сейчас -15 градусов") is True
    assert session._is_echo_or_empty("-15 градусов", "Сейчас минус пятнадцать градусов") is True
    assert session._is_echo_or_empty("минус пятнадцать", "Сейчас -15 градусов") is True
    assert session._is_echo_or_empty("-15 градусов", "Сейчас 15 градусов") is False
    assert session._is_echo_or_empty("три целых четырнадцать сотых", "Число пи 3,14.") is True
    assert session._is_echo_or_empty("три ноль пять", "Версия 3,05") is True
    assert session._is_echo_or_empty("три ноль пять", "Версия 3,5") is False
    assert (
        session._is_echo_or_empty(
            "twelve thousand eight hundred sixteen",
            "Result is 12,816.",
        )
        is True
    )
    assert session._is_echo_or_empty("twelve thousand five", "Result is 12,05.") is False
    assert session._is_echo_or_empty("nineteen eighty four", "Book 1984") is True
    assert session._is_echo_or_empty("fifteen twenty six", "Year 1526") is True
    assert session._is_echo_or_empty("пятнадцать двадцать шесть", "Год 1526") is True
    assert session._is_echo_or_empty("девятнадцать", "Код 195") is False
    assert session._is_echo_or_empty("пятнадцать", "Код 152600") is False
    assert session._is_echo_or_empty("один", "Код 0195") is False
    assert session._is_echo_or_empty("двадцать одна минута", "Осталась 21 минута") is True
    assert session._is_echo_or_empty("одно окно", "Открыто 1 окно") is True
    assert session._is_echo_or_empty("одна минута", "Осталось 11 минут") is False
    assert session._is_echo_or_empty("одна минута", "Осталось 111 минут") is False
    assert session._is_echo_or_empty("двадцать две минуты", "Прошло 22 минуты") is True
    assert session._is_echo_or_empty("двадцать две минуты", "Прошло 23 минуты") is False
    assert session._is_echo_or_empty("1 окно", "Открыто одно окно") is True
    assert session._is_echo_or_empty("1 минута", "Осталась одна минута") is True
    assert session._is_echo_or_empty("2 минуты", "Прошло две минуты") is True
    assert session._is_echo_or_empty("5 минут", "Прошло две минуты") is False
    assert session._is_echo_or_empty("1 200", "Тысяча двести рублей") is True
    assert session._is_echo_or_empty("одна двести", "Двести рублей") is False
    assert session._is_echo_or_empty("1 000 000", "Миллион рублей") is True
    assert session._is_echo_or_empty("один двести", "Двести рублей") is False
    assert session._is_echo_or_empty("1 000", "Thousand dollars") is True
    assert session._is_echo_or_empty("one hundred", "Hundred dollars") is False

    # Review regressions: false-positive guards ("Стоп!"/"Стой!", 3-letter cardinals,
    # миллион/миллиард, binary subtraction, 2 vs 12) and false-negative coverages:
    calc_ref = "Я открыл калькулятор и посчитал 144 умножить на 89. Результат равен 12816."
    assert session._is_echo_or_empty("Стоп!", calc_ref) is False
    assert session._is_echo_or_empty("Стой!", calc_ref) is False
    assert session._is_echo_or_empty("Стойте!", calc_ref) is False
    assert session._is_echo_or_empty("20 минут", "Прошло 2 минуты") is False
    assert session._is_echo_or_empty("2 минуты", "Прошло 20 минут") is False
    assert session._is_echo_or_empty("100", "Стоимость 5 рублей") is False
    assert session._is_echo_or_empty("1100", "\u0412 2026 году стоимость 15 480 рублей") is False
    assert session._is_echo_or_empty("30 минут", "Прошло 3 минуты") is False
    assert session._is_echo_or_empty("16", "Result is 6") is False
    assert session._is_echo_or_empty("andrew", "Count is 144.") is False
    assert session._is_echo_or_empty("1 000 000 000", "Миллион рублей") is False
    assert session._is_echo_or_empty("миллиард рублей", "1000000 рублей") is False
    assert session._is_echo_or_empty("миллионов", "1000000") is True
    assert session._is_echo_or_empty("милли", "1000000") is True
    assert session._is_echo_or_empty("миллион", "мил") is True
    assert session._is_echo_or_empty("миллиона", "миллиону") is True
    assert session._is_echo_or_empty("миллиампер", "1000000000") is False
    assert session._is_echo_or_empty("144 - 89", "Посчитал 144 + 89.") is False
    assert session._is_echo_or_empty("144-89", "Посчитал 144 + 89.") is False
    assert session._is_echo_or_empty("- 15 градусов", "Сейчас 15 градусов") is False
    assert session._is_echo_or_empty("144 - 89", "Посчитал 144 минус 89.") is True
    assert session._is_echo_or_empty("Результат - 12 816", "Результат равен 12816.") is True
    assert session._is_echo_or_empty("2 минуты", "Осталось 12 минут") is False
    assert session._is_echo_or_empty("2 минуты", "Осталось 112 минут") is False
    assert session._is_echo_or_empty("one million", "Result is 1,000,000.") is True
    assert session._is_echo_or_empty("миллион", "Результат равен 1.000.000.") is True
    assert (
        session._is_echo_or_empty(
            "one million two hundred thirty four thousand five hundred sixty seven",
            "Result is 1,234,567.",
        )
        is True
    )
    assert session._is_echo_or_empty("1,000", "One thousand dollars") is True
    assert session._is_echo_or_empty("12,000", "Twelve thousand") is True
    assert session._is_echo_or_empty("123,000", "One hundred twenty three thousand") is True
    assert session._is_echo_or_empty("12,000", "Twelve apples") is False
    assert session._is_echo_or_empty("1234,000", "Twelve thousand") is False
    assert (
        session._is_echo_or_empty(
            "1234,000",
            "One million two hundred thirty four thousand",
        )
        is False
    )
    assert (
        session._is_echo_or_empty(
            "one hundred twenty three thousand four hundred fifty six",
            "Count is 123,456.",
        )
        is True
    )
    assert session._is_echo_or_empty("1,000,000", "One million") is True
    assert session._is_echo_or_empty("three point one four", "Pi is 3.14") is True
    assert session._is_echo_or_empty("три точка один четыре", "Число пи 3,14") is True
    assert session._is_echo_or_empty("one point zero two five", "Ratio is 1.025") is True
    assert session._is_echo_or_empty("3.25", "Three point two five") is True
    assert session._is_echo_or_empty("3,45", "Три точка четыре пять") is True
    assert session._is_echo_or_empty("3.25", "Three point two seven") is False
    assert session._is_echo_or_empty("7.25", "Three point two five") is False
    assert session._is_echo_or_empty("тысяча", "Версия 3,5") is False
    assert session._is_echo_or_empty("пять десятых", "Версия 3,5") is True
    assert session._is_echo_or_empty("пять тысячных", "Версия 3,125") is True
    assert session._is_echo_or_empty("четыре", "Версия 3,0014") is True
    assert session._is_echo_or_empty("тысячных", "Версия 3,0014") is False
    assert (
        session._is_echo_or_empty(
            "twelve thousand eight hundred and sixteen",
            "Result is 12816.",
        )
        is True
    )
    assert session._is_echo_or_empty("one hundred and forty four", "Count is 144.") is True
    assert session._is_echo_or_empty("one hundred and one", "Count is 101.") is True
    assert session._is_echo_or_empty("one hundred and", "Count is 100.") is False
    assert session._is_echo_or_empty("ninety and nine", "Count is 99.") is False
    assert session._is_echo_or_empty("nineteen oh five", "Year 1905") is True
    assert session._is_echo_or_empty("девятнадцать ноль пять", "Год 1905") is True
    assert session._is_echo_or_empty("двадцать ноль", "Год 2000") is False
    assert session._is_echo_or_empty("пятнадцать ноль", "Год 1526") is False
    assert session._is_echo_or_empty("миллион", "Число 1234,005") is False
    assert (
        session._is_echo_or_empty(
            "двенадцать тысяч восемьсот шесть",
            "Результат равен двенадцать тысяч восемьсот шестнадцать.",
        )
        is True
    )

    # _strip_leading_echo_prefix edge cases (empty ref_text, multi-clause strip, single clause)
    assert session._strip_leading_echo_prefix("Oh. Привет.", "") == "Oh. Привет."
    assert (
        session._strip_leading_echo_prefix(
            "  Да, конечно! Проверить. Говорю, отключайся давай.  ",
            "Да, конечно, давай проверим, что нужно.",
        )
        == "Говорю, отключайся давай."
    )
    assert (
        session._strip_leading_echo_prefix(
            "Слушай внимательно. Расскажи сказку.",
            "Да, конечно, давай проверим, что нужно.",
        )
        == "Слушай внимательно. Расскажи сказку."
    )
    assert (
        session._strip_leading_echo_prefix(
            "Давай проверим.",
            "Да, конечно, давай проверим, что нужно.",
        )
        == "Давай проверим."
    )

    # No-op when not active and on empty opus_frame
    await session._finalize_utterance()
    assert rec.calls == []
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", epoch=1, seq=0, opus_frame=b""))
    assert session._utt_active is False
    assert down_events == []

    # _utt_idle_loop re-sleep when another speech frame arrives at t=600 ms
    speech_frame = encode_opus_frame(b"\x01\x00" * 320)
    await session.on_audio_up(
        voice_pb2.AudioUp(node="laptop", epoch=1, seq=1, opus_frame=speech_frame)
    )
    await clock.advance(600)
    await session.on_audio_up(
        voice_pb2.AudioUp(node="laptop", epoch=1, seq=2, opus_frame=speech_frame)
    )
    await clock.advance(650)  # 650 ms since last frame < 1200 ms -> still active
    assert session._utt_active is True
    assert rec.calls == []

    # Advance remaining 600 ms -> flushes empty transcript -> HUD_PHASE_IDLE
    await clock.advance(600)
    for _ in range(50):
        if not session._utt_active and any(
            e.hud.phase == voice_pb2.HUD_PHASE_IDLE for e in down_events if e.HasField("hud")
        ):
            break
        await asyncio.sleep(0.002)
    assert session._utt_active is False
    assert len(rec.calls) == 1
    assert any(e.hud.phase == voice_pb2.HUD_PHASE_IDLE for e in down_events if e.HasField("hud"))

    # reset_utterance cancels pending _utt_flush_task
    await session.on_audio_up(
        voice_pb2.AudioUp(node="laptop", epoch=1, seq=3, opus_frame=speech_frame)
    )
    flush_task = session._utt_flush_task
    assert flush_task is not None
    session.reset_utterance()
    await asyncio.sleep(0)
    assert flush_task.cancelled() is True
    assert session._utt_active is False

    # 1s periodic HUD_PHASE_LISTENING refresh at 50 frames (32000 bytes) + reply cancellation
    down_events.clear()
    for i in range(49):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=10 + i, opus_frame=speech_frame)
        )
    listening_before_50 = sum(
        1 for e in down_events if e.HasField("hud") and e.hud.phase == voice_pb2.HUD_PHASE_LISTENING
    )
    assert listening_before_50 == 1
    await session.on_audio_up(
        voice_pb2.AudioUp(node="laptop", epoch=1, seq=59, opus_frame=speech_frame)
    )
    listening_at_50 = sum(
        1 for e in down_events if e.HasField("hud") and e.hud.phase == voice_pb2.HUD_PHASE_LISTENING
    )
    assert listening_at_50 == 2

    # Trigger _finalize_utterance via 1600 ms silence (80 silence frames)
    vad.default_speech = False
    sil_sent = 0
    for i in range(90):
        sil_sent += 1
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=100 + i, opus_frame=speech_frame)
        )
        if not session._utt_active:
            break
    assert sil_sent == 80
    await asyncio.wait_for(first_turn_started.wait(), timeout=1.0)
    assert utterances == ["вторая реплика"]

    # Stream 1000 speech frames (640000 == _MAX_UTT_BYTES) -> auto-flushes and cancels first turn
    vad.default_speech = True
    for i in range(1000):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=200 + i, opus_frame=speech_frame)
        )
    await asyncio.sleep(0.01)
    assert session._utt_active is False
    assert utterances == ["вторая реплика", "третья"]
    assert first_cancelled is True


async def test_play_text_credit_pacing_empty_and_cancel() -> None:
    clock = FakeClock()
    rec = FakeRecognizer()
    syn = FakeSynthesizer(frames_per_call=5)
    vad = FakeVad(default_speech=False)
    turn = FakeTurnDetector(complete=True)
    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_ms=0.0,
        rtt_margin_ms=40,
    )

    down: list[voice_pb2.AudioDown] = []
    assert await session.play_text("   ", down.append) == ""
    assert session._playing is False
    assert session.played_text_for_ack(0) == ""

    # 2 clauses -> 5 frames each (1..5, 6..10)
    play_task = asyncio.create_task(
        session.play_text("Первая фраза здесь. Вторая фраза тоже.", down.append)
    )
    # Wait until credit limit pauses after 3 sent frames (3 * 20 > 40)
    for _ in range(100):
        if session.sent_seq == 3:
            break
        await clock.advance(20)
        await asyncio.sleep(0.001)
    assert session.sent_seq == 3
    assert session.played_text_for_ack(0) == ""
    assert session.played_text_for_ack(5) == "Первая фраза здесь."

    # Ack frame 3 and let playback finish
    for _ in range(60):
        if play_task.done():
            break
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=1, ack_down_seq=session.sent_seq)
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)
    played = await play_task
    assert played == "Первая фраза здесь. Вторая фраза тоже."
    assert session.played_text_for_ack(5) == "Первая фраза здесь."
    assert session.played_text_for_ack(6) == "Первая фраза здесь. Вторая фраза тоже."
    assert session._playing is False
    assert any(e.hud.phase == voice_pb2.HUD_PHASE_IDLE for e in down if e.HasField("hud"))

    # Mid-playback cancel_playback sets last_interrupted and skips HUD_PHASE_IDLE
    down2: list[voice_pb2.AudioDown] = []
    play_task2 = asyncio.create_task(session.play_text("Длинная фраза для отмены.", down2.append))
    for _ in range(100):
        if any(e.opus_frame for e in down2):
            break
        await asyncio.sleep(0.001)
    session.cancel_playback()
    await play_task2
    assert session.last_interrupted is True
    assert session._playing is False
    assert not any(e.hud.phase == voice_pb2.HUD_PHASE_IDLE for e in down2 if e.HasField("hud"))


async def test_turn_cadence_and_consonant_safe_barge_in_preroll() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(responses=["первая пауза", "стоп, сколько будет"])
    syn = FakeSynthesizer(frames_per_call=20)
    vad = FakeVad(default_speech=True)

    class _CountingTurnDetector:
        def __init__(self) -> None:
            self.calls = 0
            self.seen_lens: list[int] = []

        def is_complete(self, pcm: bytes) -> bool:
            self.calls += 1
            self.seen_lens.append(len(pcm))
            return self.calls >= 2

    turn = _CountingTurnDetector()
    utterances: list[str] = []

    async def on_utt(text: str) -> None:
        utterances.append(text)

    down: list[voice_pb2.AudioDown] = []
    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_user_utterance=on_utt,
        emit_fn=down.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        barge_in_min_rms=850.0,
    )

    loud_wave = (
        (1500).to_bytes(2, "little", signed=True) * 8
        + (-1500).to_bytes(2, "little", signed=True) * 8
    ) * 20
    quiet_wave = (
        (200).to_bytes(2, "little", signed=True) * 8 + (-200).to_bytes(2, "little", signed=True) * 8
    ) * 20
    speech_frame = encode_opus_frame(loud_wave)
    quiet_frame = encode_opus_frame(quiet_wave)

    # 1. Idle _utt_preroll (2 quiet frames) is prepended on speech onset; 680 ms silence -> 0 calls.
    vad.default_speech = False
    for i in range(2):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=900 + i, opus_frame=quiet_frame)
        )
    vad.default_speech = True
    await session.on_audio_up(
        voice_pb2.AudioUp(node="laptop", epoch=1, seq=1, opus_frame=speech_frame)
    )
    vad.default_speech = False
    for i in range(34):  # 680 ms
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=2 + i, opus_frame=quiet_frame)
        )
    assert turn.calls == 0
    assert session._utt_active is True

    # Frame 35 (700 ms) -> trims tail to 5 frames; returns False -> holds across 1000 ms.
    for i in range(16):  # +320 ms -> 1000 ms total silence
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=40 + i, opus_frame=quiet_frame)
        )
    assert turn.calls == 1
    assert turn.seen_lens == [3 * 640 + 5 * 640]
    assert session._utt_active is True

    # Resume speech, then 700 ms silence -> second check returns True -> 1 combined turn.
    vad.default_speech = True
    await session.on_audio_up(
        voice_pb2.AudioUp(node="laptop", epoch=1, seq=59, opus_frame=speech_frame)
    )
    vad.default_speech = False
    for i in range(35):  # 700 ms
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=60 + i, opus_frame=quiet_frame)
        )
    await asyncio.sleep(0.01)
    assert turn.calls == 2
    assert session._utt_active is False
    assert utterances == ["первая пауза"]

    # 2. Consonant-safe barge-in: quiet preroll -> loud onset -> quiet consonant middle.
    play_task = asyncio.create_task(
        session.play_text("Длинный ответ системы для теста.", down.append)
    )
    for _ in range(50):
        if session._playing:
            break
        await asyncio.sleep(0.001)
    assert session._playing is True

    # 2. 1 loud spike + 21 quiet frames (2 decay + 4 gap + 15 silence) resets with ZERO HOLD.
    vad.default_speech = True
    await session.on_audio_up(
        voice_pb2.AudioUp(
            node="laptop", epoch=1, seq=68, ack_down_seq=session.sent_seq, opus_frame=speech_frame
        )
    )
    for i in range(21):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=1,
                seq=69 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=quiet_frame,
            )
        )
    assert not any(e.control == voice_pb2.CONTROL_HOLD for e in down)
    assert session._speech_windows == 0

    # 3. Human consonant-safe barge-in: quiet preroll -> loud onset -> <=4-frame consonant gaps.
    vad.default_speech = False
    for i in range(5):  # 5 quiet preroll frames (100 ms)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=1,
                seq=88 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=quiet_frame,
            )
        )
    vad.default_speech = True
    # 1 loud vowel onset frame -> _speech_pcm holds post-onset only; _barge_preroll stays buffered
    await session.on_audio_up(
        voice_pb2.AudioUp(
            node="laptop", epoch=1, seq=93, ack_down_seq=session.sent_seq, opus_frame=speech_frame
        )
    )
    assert len(session._speech_pcm) == 1 * 640
    assert len(session._barge_preroll) == 5
    # Next 17 frames have quiet consonant gaps <= 4 frames between loud vowel frames.
    for i in range(17):
        frame = speech_frame if i % 4 == 3 else quiet_frame
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=1,
                seq=94 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=frame,
            )
        )
    await asyncio.sleep(0.01)
    await play_task
    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down)
    assert session._utt_active is True
    assert len(session._utt_pcm) == (5 + 18) * 640
    assert session._utt_flush_task is not None


async def test_play_text_prebuffer_burst_and_monotonic_pacing() -> None:
    clock = FakeClock()
    sleep_calls: list[float] = []

    async def tracking_sleep(sec: float) -> None:
        sleep_calls.append(sec)
        # Simulate 5 ms timer overshoot on every sleep; monotonic deadline must compensate.
        await clock.advance(sec * 1000.0 + 5.0)

    syn = FakeSynthesizer(frames_per_call=12)
    session = BareVoiceSession(
        node="laptop",
        recognizer=FakeRecognizer(),
        synthesizer=syn,
        vad=FakeVad(),
        turn_detector=FakeTurnDetector(),
        sleep_fn=tracking_sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=1200,
    )
    down: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(session.play_text("Длинная фраза для теста.", down.append))
    for _ in range(50):
        if len(sleep_calls) >= 1:
            break
        await asyncio.sleep(0.001)
    # First 8 frames (prebuffer) emitted before any sleep.
    assert sum(1 for e in down if e.opus_frame) >= 8
    await play_task
    assert sum(1 for e in down if e.opus_frame) == 12
    # 5 paced sleeps (frames 8..12): first is 0.020, then 0.015 (compensated for 5ms overshoot).
    assert len(sleep_calls) == 5
    assert abs(sleep_calls[0] - 0.020) < 1e-6
    assert abs(sleep_calls[1] - 0.015) < 1e-6


# Pipeline: Raw PCM foreground gate preserves speech onset and commits turn over background audio
async def test_raw_pcm_foreground_gate_and_background_turn_commit(caplog) -> None:
    import logging

    caplog.set_level(logging.INFO, logger="duq_voice")
    clock = FakeClock()
    rec = FakeRecognizer(
        responses=[
            "тихий голос телефона",
            "сколько времени",
            "Oh.",
            "стой хватит",
        ]
    )
    syn = FakeSynthesizer(frames_per_call=30)

    class _ResettableVad(FakeVad):
        def __init__(self) -> None:
            super().__init__(default_speech=False)
            self.resets = 0

        def reset(self) -> None:
            self.resets += 1

    vad = _ResettableVad()
    turn = FakeTurnDetector(complete=True)
    utterances: list[str] = []

    async def on_utt(text: str) -> None:
        utterances.append(text)

    down: list[voice_pb2.AudioDown] = []
    session = BareVoiceSession(
        node="phone",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_user_utterance=on_utt,
        emit_fn=down.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        barge_in_min_rms=180.0,
        speech_min_rms=90.0,
    )

    def _square_pcm(amp: int, frames: int = 1) -> bytes:
        half = amp.to_bytes(2, "little", signed=True) * 16
        neg = (-amp).to_bytes(2, "little", signed=True) * 16
        return (half + neg) * (10 * frames)

    # 1. Sub-threshold ambient noise (< speech_min_rms=90.0) across >250 frames opens ZERO
    # utterances even when VAD flags True, then 25-frame (500 ms) preroll is preserved on onset!
    ambient_and_phone = pcm_to_opus_frames(
        _square_pcm(40, 260) + _square_pcm(220, 12) + _square_pcm(20, 40)
    )
    p_idx = 0
    for i in range(260):
        vad.default_speech = i >= 200
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="phone", epoch=1, seq=p_idx + 1, opus_frame=ambient_and_phone[p_idx]
            )
        )
        p_idx += 1
    assert session._utt_active is False
    assert len(session._utt_preroll) == 25
    assert "audio_window" in caplog.text

    # Speech onset at ~220 RMS (>= 90.0) prepends full 25-frame (500 ms) preroll immediately!
    vad.default_speech = True
    for _ in range(12):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="phone", epoch=1, seq=p_idx + 1, opus_frame=ambient_and_phone[p_idx]
            )
        )
        p_idx += 1
    assert session._utt_active is True
    assert len(session._utt_preroll) == 0
    assert session._utt_speech_bytes == (25 + 12) * 640
    assert session._utt_peak_rms >= session._utt_ema_rms > 90.0

    vad.default_speech = False
    for _ in range(40):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="phone", epoch=1, seq=p_idx + 1, opus_frame=ambient_and_phone[p_idx]
            )
        )
        p_idx += 1
        await clock.advance(20)
    await asyncio.sleep(0.01)
    assert session._utt_active is False
    assert utterances == ["тихий голос телефона"]
    # stt_utt trimmed 35 trailing silence frames down to 10 frames (200 ms consonant tail):
    assert len(rec.calls[0]) == (25 + 12 + 10) * 640

    # 2. Near-field speech (~1800 RMS) over quieter background (~350 RMS < 0.25 * _utt_peak_rms)
    # commits promptly via SmartTurnDetector despite vad=True continuing on background audio!
    rec.calls.clear()
    bg_mix_frames = pcm_to_opus_frames(
        _square_pcm(1800, 16)
        + _square_pcm(350, 36)
        + _square_pcm(80, 15)
        + _square_pcm(1800, 18)
        + _square_pcm(1800, 18)
    )
    idx = 0
    vad.default_speech = True
    for _ in range(16):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=400 + idx, opus_frame=bg_mix_frames[idx])
        )
        idx += 1
    assert session._utt_active is True
    peak_during_fg = session._utt_peak_rms
    assert peak_during_fg > 1500.0
    for _ in range(36):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=400 + idx, opus_frame=bg_mix_frames[idx])
        )
        idx += 1
        await clock.advance(20)
        if not session._utt_active:
            break
    await asyncio.sleep(0.01)
    assert session._utt_active is False
    assert (
        idx == 17 + 35
    )  # 1 Opus lookahead decay frame + 35 frames (700 ms) of quieter background!
    assert utterances == ["тихий голос телефона", "сколько времени"]
    assert len(rec.calls[0]) == (5 + 17 + 10) * 640

    # 3. During assistant playback:
    # (a) sub-threshold background audio at ~80 RMS (< barge_in_min_rms=180.0) -> ZERO HOLD/CLEAR;
    # (b) breath/thump filler "Oh." at 1800 RMS -> holds then resumes (CONTROL_RESUME, no CLEAR);
    # (c) real user barge-in "стой хватит" at 1800 RMS -> interrupts cleanly (CONTROL_CLEAR)!
    vad.default_speech = True
    play_task = asyncio.create_task(
        session.play_text("Сейчас ровно восемь часов вечера, Денис.", down.append)
    )
    for _ in range(50):
        if session._playing:
            break
        await asyncio.sleep(0.001)
    assert session._playing is True

    for _ in range(15):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="phone",
                epoch=1,
                seq=400 + idx,
                ack_down_seq=session.sent_seq,
                opus_frame=bg_mix_frames[idx],
            )
        )
        idx += 1
        await clock.advance(20)
    assert not any(e.control in (voice_pb2.CONTROL_HOLD, voice_pb2.CONTROL_CLEAR) for e in down)

    # Breath filler "Oh." -> ZERO HOLD/RESUME/CLEAR, playback continues smoothly;
    # real user barge-in "стой хватит" on next rolling 240 ms probe (+12 frames) -> CLEAR!
    for _ in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="phone",
                epoch=1,
                seq=400 + idx,
                ack_down_seq=session.sent_seq,
                opus_frame=bg_mix_frames[idx],
            )
        )
        idx += 1
        await clock.advance(20)
    assert session._playing is True
    assert not any(
        e.control in (voice_pb2.CONTROL_HOLD, voice_pb2.CONTROL_RESUME, voice_pb2.CONTROL_CLEAR)
        for e in down
    )

    # Real user barge-in "стой хватит" -> CLEAR and seeds _utt_ema_rms / _utt_peak_rms!
    for _ in range(12):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="phone",
                epoch=1,
                seq=400 + idx,
                ack_down_seq=session.sent_seq,
                opus_frame=bg_mix_frames[idx],
            )
        )
        idx += 1
        await clock.advance(20)
    await play_task
    assert session.last_interrupted is True
    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down)
    assert session._utt_peak_rms > 1000.0
    assert session._utt_ema_rms == session._utt_peak_rms

    session.reset_utterance()
    assert vad.resets == 1
    assert session._utt_peak_rms == 0.0
    assert session._utt_ema_rms == 0.0
    assert len(session._utt_preroll) == 0


# Pipeline: Barge-in latches played_text before advancing ack_down_seq
async def test_barge_in_latches_played_text_before_advancing_ack_down_seq() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="хватит")
    syn = FakeSynthesizer(frames_per_call=20)  # 20 frames per clause (1..20, 21..40)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=True)

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=600,  # 30 frames credit so sent_seq advances into clause 2
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Первая фраза. Вторая фраза.", down_events.append)
    )
    # Wait until sent_seq advances into clause 2 (seq >= 25) while ack_down_seq stays in clause 1.
    for _ in range(200):
        if session.sent_seq >= 25:
            break
        await clock.advance(20)
        await asyncio.sleep(0.001)
    assert session.sent_seq >= 25

    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    for i in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk",
                epoch=1,
                seq=i + 1,
                opus_frame=speech_frame,
                ack_down_seq=5,  # still in clause 1 (frames 1..20)
            )
        )
        await clock.advance(20)

    played = await play_task
    assert session.last_interrupted is True
    assert played == "Первая фраза."
    assert session._barge_played_text is None


async def test_session_speaker_verification_gates_foreign_and_accepts_owner() -> None:
    class _StubVerifier:
        def __init__(self, *, has_owner: bool = True, match: bool = True, score: float = 0.9):
            self._has_owner = has_owner
            self._match = match
            self._score = score
            self.verify_calls: list[bytes] = []

        def extract_embedding(self, pcm_s16le: bytes) -> list[float]:
            return [1.0, 0.0]

        def verify(self, pcm_s16le: bytes) -> tuple[bool, float]:
            self.verify_calls.append(pcm_s16le)
            return self._match, self._score

        def set_owner_embedding(
            self, embedding: list[float], threshold: float | None = None
        ) -> tuple[bool, int]:
            return bool(embedding), len(embedding)

        def has_owner(self) -> bool:
            return self._has_owner

    clock = FakeClock()
    rec = FakeRecognizer(default_text="привет")
    syn = FakeSynthesizer()
    vad = FakeVad()
    turn = FakeTurnDetector(complete=True)
    verifier = _StubVerifier(has_owner=True, match=False, score=0.12)
    captured_pcm: list[bytes] = []
    utterances: list[str] = []
    down_events: list[voice_pb2.AudioDown] = []

    async def on_utt(text: str) -> None:
        utterances.append(text)

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=verifier.verify,
        on_utterance_pcm=captured_pcm.append,
        on_user_utterance=on_utt,
        emit_fn=down_events.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )

    # 1. Foreign utterance >= 17600 bytes -> rejected before STT & BrainEvent
    session._utt_active = True
    session._utt_pcm = bytearray(b"\x10\x00" * 9000)  # 18000 bytes
    await session._finalize_utterance()
    assert len(captured_pcm) == 1
    assert len(verifier.verify_calls) == 1
    assert rec.calls == []
    assert utterances == []
    assert down_events[-1].hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert down_events[-1].hud.status_text == "Voice filtered (speaker mismatch)"

    # 2. Owner utterance >= 17600 bytes -> verified and transcribed
    verifier._match = True
    verifier._score = 0.88
    session._utt_active = True
    session._utt_pcm = bytearray(b"\x10\x00" * 9000)
    await session._finalize_utterance()
    await asyncio.sleep(0)
    assert len(captured_pcm) == 2
    assert len(verifier.verify_calls) == 2
    assert len(rec.calls) == 1
    assert utterances == ["привет"]
    assert down_events[-1].hud.phase == voice_pb2.HUD_PHASE_THINKING

    # 3. Exact 0.5s utterance (16000 bytes) -> captured, verified, goes to STT
    session._utt_active = True
    session._utt_pcm = bytearray(b"\x10\x00" * 8000)  # 16000 bytes
    await session._finalize_utterance()
    await asyncio.sleep(0)
    assert len(captured_pcm) == 3
    assert len(verifier.verify_calls) == 3
    assert len(rec.calls) == 2
    assert utterances == ["привет", "привет"]

    # 4. Very short utterance (< 16000 bytes) -> not captured, skips verify, goes to STT
    session._utt_active = True
    session._utt_pcm = bytearray(b"\x10\x00" * 4000)  # 8000 bytes
    await session._finalize_utterance()
    await asyncio.sleep(0)
    assert len(captured_pcm) == 3
    assert len(verifier.verify_calls) == 3
    assert len(rec.calls) == 3


# Pipeline: Speaker check trims trailing silence and emits mismatch status
async def test_pipeline_speaker_check_trims_trailing_silence_and_emits_mismatch_status() -> None:
    class _Verifier:
        def __init__(self) -> None:
            self.calls: list[bytes] = []

        def verify(self, pcm_s16le: bytes) -> tuple[bool, float]:
            self.calls.append(pcm_s16le)
            if pcm_s16le.startswith(b"\x00\x08") and b"\x00\x00" * 320 not in pcm_s16le:
                return True, 0.34
            return False, 0.11

    class _ThresholdVad:
        def is_speech(self, pcm_s16le: bytes) -> bool:
            return not self._silent

        _silent: bool = False

    clock = FakeClock()
    rec = FakeRecognizer(default_text="открой браузер")
    syn = FakeSynthesizer()
    vad = _ThresholdVad()
    turn = FakeTurnDetector(complete=True)
    verifier = _Verifier()
    utterances: list[str] = []
    enrolled_clips: list[bytes] = []
    down_events: list[voice_pb2.AudioDown] = []

    async def on_utt(text: str) -> None:
        utterances.append(text)

    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=verifier.verify,
        on_utterance_pcm=enrolled_clips.append,
        on_user_utterance=on_utt,
        emit_fn=down_events.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )
    # Bypass Opus decoding so exact raw PCM bytes flow into on_audio_up.
    raw_frame_box = [b"\x00\x08" * 320]
    session._opus_decoder.decode = lambda _f: raw_frame_box[0]  # type: ignore[method-assign]

    # 1. Owner speaks 30 frames (600ms >= 0.5s) followed by 40 frames (800ms) of trailing silence.
    vad._silent = False
    for _ in range(30):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"opus"))
    vad._silent = True
    raw_frame_box[0] = b"\x00\x00" * 320
    for _ in range(40):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"opus"))
    await asyncio.sleep(0)

    assert utterances == ["открой браузер"]
    assert len(enrolled_clips) == 1
    assert enrolled_clips[0] == (b"\x00\x08" * 320) * 30
    assert verifier.calls == [(b"\x00\x08" * 320) * 30]
    assert len(rec.calls[0]) == 40 * 640  # 30 speech frames + 10-frame (200 ms) consonant tail
    assert down_events[-1].hud.phase == voice_pb2.HUD_PHASE_THINKING

    # 2. Foreign speaker fails verification after thinking finishes; HUD shows mismatch status.
    session.clear_thinking()
    verifier.calls.clear()
    vad._silent = False
    raw_frame_box[0] = b"\x00\x02" * 320
    for _ in range(30):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"opus"))
    vad._silent = True
    raw_frame_box[0] = b"\x00\x00" * 320
    for _ in range(40):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"opus"))

    assert utterances == ["открой браузер"]
    assert len(verifier.calls) == 1
    assert down_events[-1].hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert down_events[-1].hud.status_text == "Voice filtered (speaker mismatch)"

    # 3. Exact 16000-byte verify_utt boundary for enrollment & speaker verification.
    enrolled_clips.clear()
    verifier.calls.clear()
    exact_16k = b"\x00\x08" * 8000
    session._utt_active = True
    session._utt_pcm = bytearray(exact_16k + b"\x00\x00" * 3200)
    session._utt_speech_bytes = len(exact_16k)
    await session._finalize_utterance()
    await asyncio.sleep(0)
    assert enrolled_clips == [exact_16k]
    assert verifier.calls == [exact_16k]


async def test_session_on_speaker_rejected_callback_suppresses_or_forwards_hud() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="привет")
    syn = FakeSynthesizer()
    vad = FakeVad()
    turn = FakeTurnDetector(complete=True)
    down_events: list[voice_pb2.AudioDown] = []
    rejected_calls: list[bool] = []
    reject_return = True

    def on_rejected() -> bool:
        rejected_calls.append(True)
        return reject_return

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=lambda _pcm: (False, 0.1),
        on_speaker_rejected=on_rejected,
        emit_fn=down_events.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )

    # 1. Callback returns True -> HUD_PHASE_IDLE mismatch status is suppressed.
    session._utt_active = True
    session._utt_pcm = bytearray(b"\x10\x00" * 9000)
    await session._finalize_utterance()
    assert len(rejected_calls) == 1
    assert down_events == []
    assert rec.calls == []

    # 2. Callback returns False -> HUD_PHASE_IDLE mismatch status is emitted.
    reject_return = False
    session._utt_active = True
    session._utt_pcm = bytearray(b"\x10\x00" * 9000)
    await session._finalize_utterance()
    assert len(rejected_calls) == 2
    assert len(down_events) == 1
    assert down_events[0].hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert down_events[0].hud.status_text == "Voice filtered (speaker mismatch)"
    assert rec.calls == []


async def test_barge_in_speaker_mismatch_resumes_playback(caplog: object) -> None:
    import pytest

    assert isinstance(caplog, pytest.LogCaptureFixture)
    caplog.set_level(logging.INFO, logger="duq_voice")
    clock = FakeClock()
    rec = FakeRecognizer(default_text="стой")
    syn = FakeSynthesizer(frames_per_call=60)
    vad = FakeVad()
    turn = FakeTurnDetector(complete=True)
    canceled: list[str] = []

    async def on_cancel(played_text: str) -> None:
        canceled.append(played_text)

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=lambda _pcm: (False, 0.1046),
        on_barge_in_cancel=on_cancel,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Длинная фраза для проверки чужого голоса.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    for i in range(25):  # 25 * 640 = 16000 bytes (>= 16000) and 25 * 20 = 500 ms >= 360 ms
        vad.speech_flags.append(True)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk",
                epoch=1,
                seq=i + 1,
                opus_frame=speech_frame,
                ack_down_seq=len(down_events),
            )
        )
        await clock.advance(20)

    silence_frame = encode_opus_frame(b"\x00\x00" * 320)
    for i in range(100):
        if play_task.done():
            break
        vad.speech_flags.append(False)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=30 + i, opus_frame=silence_frame, ack_down_seq=60
            )
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)

    await play_task

    controls = [e.control for e in down_events if e.control != voice_pb2.CONTROL_UNSPECIFIED]
    assert controls == []
    assert session.last_interrupted is False
    assert session.epoch == 1
    assert canceled == []
    assert "barge_in_speaker_verified" in caplog.text
    assert "0.105" in caplog.text


async def test_barge_in_speaker_match_commits_barge_in() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="стой хватит")
    syn = FakeSynthesizer(frames_per_call=60)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=True)
    canceled: list[str] = []
    verify_calls: list[int] = []

    def verifier(pcm: bytes) -> tuple[bool, float]:
        verify_calls.append(len(pcm))
        return True, 0.72

    async def on_cancel(played_text: str) -> None:
        canceled.append(played_text)

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=verifier,
        on_barge_in_cancel=on_cancel,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Длинная фраза для проверки своего голоса.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    # 19 frames = 12160 bytes (< 12800 = 400 ms): must not probe yet
    for i in range(19):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=speech_frame, ack_down_seq=10
            )
        )
        await clock.advance(20)

    mid_controls = [e.control for e in down_events if e.control != voice_pb2.CONTROL_UNSPECIFIED]
    assert mid_controls == []
    assert verify_calls == []

    # 20th frame reaches exact 12800 bytes (400 ms) -> verifies and commits barge-in
    await session.on_audio_up(
        voice_pb2.AudioUp(node="desk", epoch=1, seq=20, opus_frame=speech_frame, ack_down_seq=10)
    )
    await clock.advance(20)

    await play_task

    controls = [e.control for e in down_events if e.control != voice_pb2.CONTROL_UNSPECIFIED]
    assert voice_pb2.CONTROL_CLEAR in controls
    assert verify_calls == [12800]
    assert session.last_interrupted is True
    assert session.epoch == 2
    assert len(canceled) == 1


async def test_barge_in_18_frames_under_360ms_commits_without_verifier() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="стой")
    syn = FakeSynthesizer(frames_per_call=40)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=True)

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Длинная фраза для восемнадцати кадров.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    # 17 frames at 10ms = 160ms (< 360ms, < 18 frames) -> not committed yet
    for i in range(17):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=speech_frame, ack_down_seq=10
            )
        )
        await clock.advance(10)
    assert not any(e.control == voice_pb2.CONTROL_CLEAR for e in down_events)

    # 18th frame -> commits via _speech_windows >= 18 even with elapsed_ms == 170 < 360
    await session.on_audio_up(
        voice_pb2.AudioUp(node="desk", epoch=1, seq=18, opus_frame=speech_frame, ack_down_seq=10)
    )
    await clock.advance(10)
    await play_task

    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down_events)
    assert session.last_interrupted is True


async def test_barge_in_preroll_reaches_16000_bytes_before_raw_pcm() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="стой")
    syn = FakeSynthesizer(frames_per_call=60)
    vad = FakeVad()
    turn = FakeTurnDetector(complete=True)
    verify_calls: list[int] = []

    def verifier(pcm: bytes) -> tuple[bool, float]:
        verify_calls.append(len(pcm))
        return True, 0.85

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=verifier,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Длинная фраза для теста преролла.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    silence_frame = encode_opus_frame(b"\x00\x00" * 320)
    for i in range(5):  # 5 * 640 = 3200 bytes in _barge_preroll
        vad.speech_flags.append(False)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=silence_frame, ack_down_seq=10
            )
        )
        await clock.advance(20)

    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    # 19 speech frames: _barge_preroll is NOT mixed into _speech_pcm during CAMPPlus probe
    for i in range(19):
        vad.speech_flags.append(True)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=10 + i, opus_frame=speech_frame, ack_down_seq=10
            )
        )
        await clock.advance(20)
    assert verify_calls == []

    # 20th post-onset frame (12800 B = 400 ms) probes cleanly, and _commit_barge_in
    # prepends the 5 _barge_preroll frames into _utt_pcm for STT!
    vad.speech_flags.append(True)
    await session.on_audio_up(
        voice_pb2.AudioUp(node="desk", epoch=1, seq=30, opus_frame=speech_frame, ack_down_seq=10)
    )
    await clock.advance(20)

    await play_task

    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down_events)
    assert verify_calls == [12800]
    assert len(session._utt_pcm) == (5 + 20) * 640
    assert session.last_interrupted is True


async def test_barge_in_exact_360ms_commits_without_verifier() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="стой")
    syn = FakeSynthesizer(frames_per_call=40)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=True)

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Длинная фраза для тридцати миллисекунд.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    # 17 frames -> _speech_windows = 17 (< 18) -> not committed yet
    for i in range(17):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=speech_frame, ack_down_seq=10
            )
        )
        await clock.advance(20)
    assert not any(e.control == voice_pb2.CONTROL_CLEAR for e in down_events)

    # 18th frame -> _speech_windows = 18 (exact 360ms boundary) -> commits barge-in
    await session.on_audio_up(
        voice_pb2.AudioUp(node="desk", epoch=1, seq=18, opus_frame=speech_frame, ack_down_seq=10)
    )
    await clock.advance(20)
    await play_task

    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down_events)
    assert session.last_interrupted is True


async def test_barge_in_short_noise_burst_with_verify_speaker_resumes_playback() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="ой")
    syn = FakeSynthesizer(frames_per_call=40)
    vad = FakeVad()
    turn = FakeTurnDetector(complete=True)
    verify_calls: list[int] = []

    def verifier(pcm: bytes) -> tuple[bool, float]:
        verify_calls.append(len(pcm))
        return True, 0.90

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=verifier,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    down_events: list[voice_pb2.AudioDown] = []
    play_task = asyncio.create_task(
        session.play_text("Длинная фраза при коротком шуме.", down_events.append)
    )
    for _ in range(200):
        if any(e.opus_frame for e in down_events):
            break
        await asyncio.sleep(0.001)

    # 8 speech frames = 5120 bytes (< 16000) -> zero HOLD/CLEAR, then silence -> finishes playback
    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    for i in range(8):
        vad.speech_flags.append(True)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk",
                epoch=1,
                seq=i + 1,
                opus_frame=speech_frame,
                ack_down_seq=len(down_events),
            )
        )
        await clock.advance(20)

    silence_frame = encode_opus_frame(b"\x00\x00" * 320)
    for i in range(100):
        if play_task.done():
            break
        vad.speech_flags.append(False)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=10 + i, opus_frame=silence_frame, ack_down_seq=40
            )
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)

    await play_task

    controls = [e.control for e in down_events if e.control != voice_pb2.CONTROL_UNSPECIFIED]
    assert controls == []
    assert session.last_interrupted is False
    assert session.epoch == 1
    assert verify_calls == []
    assert rec.calls == []


async def test_finalize_utterance_trims_trailing_silence_and_skips_short_speech() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="привет")
    syn = FakeSynthesizer()
    vad = FakeVad()
    turn = FakeTurnDetector(complete=True)
    verify_calls: list[bytes] = []

    def verifier(pcm: bytes) -> tuple[bool, float]:
        verify_calls.append(pcm)
        return True, 0.90

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=verifier,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )

    # 1. Trailing silence is trimmed at _utt_speech_bytes for verifier; STT keeps 200ms (6400B) tail
    speech_20k = b"\x10\x00" * 10000
    silence_20k = b"\x00\x00" * 10000
    session._utt_active = True
    session._utt_pcm = bytearray(speech_20k + silence_20k)
    session._utt_speech_bytes = len(speech_20k)
    await session._finalize_utterance()
    assert verify_calls == [speech_20k]
    assert rec.calls == [speech_20k + silence_20k[:6400]]
    assert session._utt_speech_bytes == 0

    # 2. Short speech (< 16000 bytes) skips speaker verification even when trailing silence >= 17600
    verify_calls.clear()
    rec.calls.clear()
    speech_8k = b"\x10\x00" * 4000
    session._utt_active = True
    session._utt_pcm = bytearray(speech_8k + silence_20k)
    session._utt_speech_bytes = len(speech_8k)
    await session._finalize_utterance()
    assert verify_calls == []
    assert rec.calls == [speech_8k + silence_20k[:6400]]


async def test_foreground_ema_peak_tracking_and_max_silence_over_background() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="проверка пика")
    syn = FakeSynthesizer()
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=False)
    utterances: list[str] = []

    async def on_utt(text: str) -> None:
        utterances.append(text)

    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_user_utterance=on_utt,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        speech_min_rms=100.0,
    )
    frame_box = [b"\x00\x00" * 320]
    session._opus_decoder.decode = lambda _f: frame_box[0]  # type: ignore[method-assign]

    def _const_frame(val: int) -> bytes:
        return val.to_bytes(2, "little", signed=True) * 320

    # Exact speech_min_rms boundary: 99 < 100 ignored, 100 >= 100 starts utterance!
    frame_box[0] = _const_frame(99)
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"f"))
    assert session._utt_active is False

    frame_box[0] = _const_frame(100)
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"f"))
    assert session._utt_active is True
    assert session._utt_ema_rms == 100.0
    assert session._utt_peak_rms == 100.0

    # Rising foreground speech updates EMA (0.75 * 100 + 0.25 * 2100 = 600) and peak:
    frame_box[0] = _const_frame(2100)
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"f"))
    assert abs(session._utt_ema_rms - 600.0) < 1e-6
    assert abs(session._utt_peak_rms - 600.0) < 1e-6

    # Frame at exact 0.25 * _utt_peak_rms (150 >= 150) counts as foreground speech (resets silence)
    frame_box[0] = _const_frame(149)
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"f"))
    assert session._utt_silence_ms == 20.0

    frame_box[0] = _const_frame(150)
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"f"))
    assert session._utt_silence_ms == 0.0
    # Lower foreground frame lowers EMA (0.75 * 600 + 0.25 * 150 = 487.5), keeping peak (600)
    assert abs(session._utt_ema_rms - 487.5) < 1e-6
    assert abs(session._utt_peak_rms - 600.0) < 1e-6

    # SmartTurnDetector returns False at 700 ms; _MAX_TURN_SILENCE_MS (1600 ms = 80 frames) commits!
    frame_box[0] = _const_frame(140)
    for _ in range(79):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"f"))
    assert session._utt_active is True
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"f"))
    await asyncio.sleep(0)
    assert session._utt_active is False
    assert utterances == ["проверка пика"]

    # Leading quieter background (>25 frames at 120 RMS) before loud foreground speech (30 frames at
    # 2000 RMS) is trimmed to 25-frame (500 ms) preroll for STT and exact foreground for verifier!
    verify_seen: list[bytes] = []
    session._verify_speaker = lambda pcm: (verify_seen.append(pcm) is None, 0.9)
    rec.calls.clear()
    frame_box[0] = _const_frame(120)
    for _ in range(40):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"f"))
    frame_box[0] = _const_frame(2000)
    for _ in range(30):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"f"))
    frame_box[0] = _const_frame(120)
    for _ in range(80):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", opus_frame=b"f"))
    await asyncio.sleep(0)
    assert verify_seen == [_const_frame(2000) * 30]
    assert len(rec.calls[0]) == (25 + 30 + 10) * 640


# Pipeline: Rolling double-talk barge-in skips playback holds and preserves Thinking HUD
async def test_pipeline_rolling_double_talk_barge_in_and_thinking_hud_protection() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="стоп открой почту")
    syn = FakeSynthesizer(frames_per_call=200)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=True)
    half_duplex_calls: list[int] = []
    barge_calls: list[int] = []
    utterances: list[str] = []
    rejected_cb_calls: list[bool] = []
    down: list[voice_pb2.AudioDown] = []

    def half_duplex_verifier(pcm: bytes) -> tuple[bool, float]:
        half_duplex_calls.append(len(pcm))
        return False, 0.18

    def barge_verifier(pcm: bytes) -> tuple[bool, float]:
        barge_calls.append(len(pcm))
        # Succeeds once rolling window reaches >= 36 frames (0.72 s = 23040 bytes),
        # probing at 20 (0.40s), 28 (0.56s), and 36 (0.72s).
        if len(pcm) >= 36 * 640:
            return True, 0.19
        return False, 0.12

    async def on_utt(text: str) -> None:
        utterances.append(text)

    def on_rejected() -> bool:
        rejected_cb_calls.append(True)
        return True

    session = BareVoiceSession(
        node="pc",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=half_duplex_verifier,
        verify_barge_speaker=barge_verifier,
        on_speaker_rejected=on_rejected,
        on_user_utterance=on_utt,
        emit_fn=down.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=800,
    )
    frame_box = [b"\x00\x06" * 320]
    session._opus_decoder.decode = lambda _f: frame_box[0]  # type: ignore[method-assign]

    # 1. Stale uncommitted pre-playback _utt_pcm and _utt_preroll are wiped at play_text start!
    session._utt_active = True
    session._utt_barge_verified = True
    session._utt_pcm.extend(b"\x99\x00" * 5000)
    session._utt_preroll.append(b"\x11\x00" * 320)
    session._utt_ema_rms = 450.0
    session._utt_peak_rms = 900.0
    session._utt_speech_bytes = 10000
    session._utt_silence_ms = 200.0
    session._turn_checked = True
    session._thinking = True

    play_task = asyncio.create_task(
        session.play_text("Очень длинный голосовой ответ ассистента для double-talk.", down.append)
    )
    for _ in range(100):
        if any(e.opus_frame for e in down):
            break
        await asyncio.sleep(0.001)
    assert session._utt_active is False
    assert session._utt_barge_verified is False
    assert len(session._utt_pcm) == 0
    assert len(session._utt_preroll) == 0
    assert session._utt_ema_rms == 0.0
    assert session._utt_peak_rms == 0.0
    assert session._utt_speech_bytes == 0
    assert session._utt_silence_ms == 0.0
    assert session._turn_checked is False
    assert session._thinking is False

    # 2. Rolling 2.0s cap (64000B = 100 frames) when borderline double-talk (score=0.08 >= 0.08)
    # runs 105 frames, whereas low-score (< 0.08) foreign/TTS bleed evicts stale prefixes to 7680 B:
    def _borderline_barge(pcm: bytes) -> tuple[bool, float]:
        barge_calls.append(len(pcm))
        return False, 0.08

    session._verify_barge_speaker = _borderline_barge
    for i in range(105):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="pc", epoch=1, seq=i + 1, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
        await clock.advance(20)
    assert len(session._speech_pcm) == 64000
    assert not any(
        e.control in (voice_pb2.CONTROL_HOLD, voice_pb2.CONTROL_RESUME, voice_pb2.CONTROL_CLEAR)
        for e in down
    )
    # 15 non-speech frames (300 ms) reset the rolling probe cleanly; 14 frames do not!
    vad.default_speech = False
    for i in range(14):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="pc", epoch=1, seq=200 + i, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
    assert session._speech_windows == 105
    await session.on_audio_up(
        voice_pb2.AudioUp(
            node="pc", epoch=1, seq=215, ack_down_seq=session.sent_seq, opus_frame=b"f"
        )
    )
    assert session._speech_windows == 0
    assert len(session._speech_pcm) == 0

    # 3. Restore double-talk barge_verifier: probes at 20 frames (0.40s -> miss),
    # 28 frames (0.56s -> miss, _speech_pcm NOT cleared!), and 36 frames (0.72s -> MATCH & CLEAR!).
    session._verify_barge_speaker = barge_verifier
    barge_calls.clear()
    vad.default_speech = True
    for i in range(36):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="pc", epoch=1, seq=300 + i, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
        await clock.advance(20)
    await play_task
    assert barge_calls == [20 * 640, 28 * 640, 36 * 640]
    assert session.last_interrupted is True
    assert session._utt_active is True
    assert session._utt_barge_verified is True
    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down)
    assert not any(e.control in (voice_pb2.CONTROL_HOLD, voice_pb2.CONTROL_RESUME) for e in down)

    # 4. Post-barge-in _finalize_utterance skips half_duplex_verifier (which returns False @ 0.18)!
    vad.default_speech = False
    for i in range(35):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="pc", epoch=2, seq=400 + i, opus_frame=b"f")
        )
        await clock.advance(20)
    await asyncio.sleep(0)
    assert half_duplex_calls == []
    assert utterances == ["стоп открой почту"]
    assert session._thinking is True
    assert down[-1].hud.phase == voice_pb2.HUD_PHASE_THINKING

    # 5. While _thinking is True:
    # - unverified speech onset + 50 frames (1s tick) emit ZERO HUD_PHASE_LISTENING
    # - foreign mismatch emits ZERO "Voice filtered" HUD_PHASE_IDLE and calls on_rejected 0 times
    # - empty transcription emits ZERO HUD_PHASE_IDLE
    down.clear()
    vad.default_speech = True
    for i in range(55):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="pc", epoch=2, seq=500 + i, opus_frame=b"f")
        )
    assert down == []
    vad.default_speech = False
    for i in range(35):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="pc", epoch=2, seq=560 + i, opus_frame=b"f")
        )
        await clock.advance(20)
    assert len(half_duplex_calls) == 1
    assert rejected_cb_calls == []
    assert down == []
    assert session._thinking is True

    # Empty transcript on short (<16k) noise during _thinking also preserves Thinking!
    rec.default_text = ""
    vad.default_speech = True
    for i in range(5):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="pc", epoch=2, seq=600 + i, opus_frame=b"f")
        )
    vad.default_speech = False
    for i in range(35):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="pc", epoch=2, seq=610 + i, opus_frame=b"f")
        )
        await clock.advance(20)
    assert down == []
    assert session._thinking is True

    # 6. Trailing 3-frame silence probe commits when user stops speaking between 8-frame probes!
    down2: list[voice_pb2.AudioDown] = []
    rec.default_text = "да стой"
    session._verify_barge_speaker = lambda pcm: (len(pcm) >= 24 * 640, 0.21)
    play_task2 = asyncio.create_task(
        session.play_text("Ещё один длинный ответ для проверки хвоста.", down2.append)
    )
    for _ in range(100):
        if any(e.opus_frame for e in down2):
            break
        await asyncio.sleep(0.001)
    vad.default_speech = True
    # 22 frames: probed at 20 (failed because 20 < 24), 22 < 28 so not re-probed yet during speech
    for i in range(22):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="pc", epoch=2, seq=700 + i, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
        await clock.advance(20)
    assert session._playing is True
    # 3 trailing silence frames extend _speech_pcm to 25 frames (>= 24) and probe once -> CLEAR!
    vad.default_speech = False
    for i in range(3):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="pc", epoch=2, seq=730 + i, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
        await clock.advance(20)
    await play_task2
    assert session.last_interrupted is True
    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down2)


# Pipeline: Adaptive barge-in guard and post-onset speaker check reject background video
async def test_pipeline_adaptive_barge_in_guard_and_post_onset_speaker_check() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(responses=["запусти", "вторая команда", "да"], default_text="стоп сейчас")
    syn = FakeSynthesizer(frames_per_call=400)
    vad = FakeVad(default_speech=False)
    turn = FakeTurnDetector(complete=True)
    verify_seen: list[bytes] = []
    barge_seen: list[bytes] = []
    utterances: list[str] = []
    down: list[voice_pb2.AudioDown] = []

    def _const_frame(amp: int) -> bytes:
        return amp.to_bytes(2, "little", signed=True) * 320

    bg_video_frame = _const_frame(1100)
    owner_frame = _const_frame(10000)
    owner_sustain_frame = _const_frame(650)
    owner_soft_consonant = _const_frame(380)
    owner_louder_frame = _const_frame(12000)
    loud_foreign_frame = _const_frame(4000)

    def half_duplex_verifier(pcm: bytes) -> tuple[bool, float]:
        verify_seen.append(pcm)
        # Fails if pre-onset background video preroll or foreign frame leaked into verify_utt!
        if bg_video_frame in pcm or loud_foreign_frame in pcm:
            return False, 0.05
        return True, 0.46

    barge_mode = ["low_score"]

    def barge_verifier(pcm: bytes) -> tuple[bool, float]:
        barge_seen.append(pcm)
        if barge_mode[0] == "low_score":
            return False, 0.04
        if barge_mode[0] == "tts_spike":
            return True, 0.419
        if barge_mode[0] == "borderline_owner":
            return True, 0.24
        if loud_foreign_frame in pcm or bg_video_frame in pcm:
            return False, 0.05
        return True, 0.42

    async def on_utt(text: str) -> None:
        utterances.append(text)

    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=half_duplex_verifier,
        verify_barge_speaker=barge_verifier,
        on_user_utterance=on_utt,
        emit_fn=down.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=1000,
        barge_in_min_rms=550.0,
        speech_min_rms=350.0,
    )
    assert session._utt_onset_offset == 0
    session._utt_onset_offset = 640
    session.reset_utterance()
    assert session._utt_onset_offset == 0
    frame_box = [bg_video_frame]
    session._opus_decoder.decode = lambda _f: frame_box[0]  # type: ignore[method-assign]

    # 1. 25 frames (500 ms = 16000 B) of 3000-RMS background video sit in _utt_preroll (vad=False),
    # followed by 35 frames (0.7 s) of 10000-RMS "Запусти!". verify_utt MUST exclude all preroll
    # bytes (< _utt_onset_offset), while stt_utt keeps the 25-frame preroll!
    for i in range(25):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=i + 1, opus_frame=b"f"))
    assert len(session._utt_preroll) == 25

    vad.default_speech = True
    frame_box[0] = owner_frame
    for i in range(35):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=30 + i, opus_frame=b"f"))
    vad.default_speech = False
    frame_box[0] = _const_frame(100)
    for i in range(35):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=70 + i, opus_frame=b"f"))
        await clock.advance(20)
    await asyncio.sleep(0)

    assert utterances == ["запусти"]
    assert verify_seen == [owner_frame * 35]
    assert len(rec.calls[0]) == (25 + 35 + 10) * 640
    assert abs(session._owner_rms_ema - 10000.0) < 1e-6

    # Second verified utterance at 12000 RMS blends _owner_rms_ema -> 0.7*10000 + 0.3*12000 = 10600
    session.clear_thinking()
    vad.default_speech = True
    frame_box[0] = owner_louder_frame
    for i in range(30):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=120 + i, opus_frame=b"f"))
    vad.default_speech = False
    frame_box[0] = _const_frame(100)
    for i in range(35):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=160 + i, opus_frame=b"f"))
        await clock.advance(20)
    await asyncio.sleep(0)
    assert abs(session._owner_rms_ema - 10600.0) < 1e-6

    # Short (< 0.5 s = 20 frames) owner command after 25 preroll frames: verify_utt is 20 frames
    # (< 16000 B, NOT 25 + 20 = 45 frames!), skipping speaker rejection while STT keeps preroll!
    session.clear_thinking()
    verify_seen.clear()
    rec.calls.clear()
    vad.default_speech = False
    frame_box[0] = bg_video_frame
    for i in range(25):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=200 + i, opus_frame=b"f"))
    vad.default_speech = True
    frame_box[0] = owner_frame
    for i in range(20):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=230 + i, opus_frame=b"f"))
    vad.default_speech = False
    frame_box[0] = _const_frame(100)
    for i in range(35):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=260 + i, opus_frame=b"f"))
        await clock.advance(20)
    await asyncio.sleep(0)
    assert verify_seen == []
    assert utterances[-1] == "да"
    assert len(rec.calls[0]) == (25 + 20 + 10) * 640

    # 2. During play_text:
    # (a) 1100-RMS background hum (< min(1150, 0.12 * 10600) = 1150.0) triggers ZERO onset probes!
    play_task = asyncio.create_task(
        session.play_text("Хорошо, обращайся в любое время. Длинный ответ ассистента.", down.append)
    )
    for _ in range(100):
        if any(e.opus_frame for e in down):
            break
        await asyncio.sleep(0.001)

    vad.default_speech = True
    frame_box[0] = bg_video_frame
    for i in range(40):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop", epoch=1, seq=300 + i, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
        await clock.advance(20)
    assert session._speech_windows == 0
    assert barge_seen == []

    # (b) Continuous 4000-RMS foreign/TTS bleed (score=0.04 < 0.08) evicts stale prefixes to 7680 B
    # (12 frames) on every probe and NEVER locks out the mic even after 100 continuous frames!
    barge_mode[0] = "low_score"
    frame_box[0] = loud_foreign_frame
    for i in range(100):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop", epoch=1, seq=350 + i, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
        await clock.advance(20)
    assert len(barge_seen) == 11  # 20, 28, 36, 44, 52, 60, 68, 76, 84, 92, 100 -> each 12800 B!
    assert all(len(p) == 20 * 640 for p in barge_seen)
    assert len(session._speech_pcm) == 12 * 640  # trimmed right at frame 100!

    # (c) Marginal Piper TTS self-echo spike (score=0.419 < 0.42) transcribing "Время." (active
    # clause echo of "Хорошо, обращайся в любое время.") is suppressed while retaining context!
    barge_seen.clear()
    barge_mode[0] = "tts_spike"
    rec.default_text = "Время."
    for i in range(8):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop", epoch=1, seq=460 + i, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
        await clock.advance(20)
    assert len(barge_seen) == 1
    assert session._playing is True
    assert len(session._speech_pcm) == 20 * 640

    # 15 non-speech frames reset the probe; then normal post-AEC conversational speech
    # (1200 RMS >= 1150 onset, 650 RMS >= 550 sustain, 380 RMS soft consonants) interrupts cleanly!
    vad.default_speech = False
    for i in range(15):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop", epoch=1, seq=480 + i, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
    assert session._speech_windows == 0

    # High-confidence owner (score=0.42 >= 0.42) skips STT double-gate even if rec matches clause!
    rec.default_text = "ответ"
    frame_box[0] = bg_video_frame
    for i in range(5):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop", epoch=1, seq=500 + i, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
    barge_seen.clear()
    rec_calls_before = len(rec.calls)
    barge_mode[0] = "owner"
    vad.default_speech = True
    post_aec_onset = _const_frame(1200)
    natural_phrase = [post_aec_onset] + [owner_sustain_frame] * 15 + [owner_soft_consonant] * 4
    for i, fr_pcm in enumerate(natural_phrase):
        frame_box[0] = fr_pcm
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop", epoch=1, seq=510 + i, ack_down_seq=session.sent_seq, opus_frame=b"f"
            )
        )
        await clock.advance(20)
    await play_task
    expected_phrase = b"".join(natural_phrase)
    assert barge_seen == [expected_phrase]
    assert len(rec.calls) == rec_calls_before  # score 0.42 >= 0.42 skipped barge STT!
    assert session.last_interrupted is True
    assert session._utt_onset_offset == 0
    assert bytes(session._utt_pcm) == (bg_video_frame * 5) + expected_phrase

    # And borderline owner double-talk (score=0.24 < 0.35) defers at 20 continuous frames
    # (< 22400 B) and commits immediately once the short command finishes (3 silence frames)!
    session.reset_utterance()
    rec.default_text = "стоп сейчас"
    barge_mode[0] = "borderline_owner"
    play_border = asyncio.create_task(
        session.play_text("Хорошо, обращайся в любое время.", down.append)
    )
    for _ in range(100):
        if session._playing:
            break
        await asyncio.sleep(0.001)
    for i, fr_pcm in enumerate(natural_phrase):
        frame_box[0] = fr_pcm
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=550 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
        await clock.advance(20)
    assert session._playing is True
    vad.default_speech = False
    for i in range(3):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=575 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
        await clock.advance(20)
    await _finish_play(session, play_border, interrupted=True)

    # 3. Boundary checks for _finalize_utterance (onset_offset + fg_start + utt_peak_rms == 0)
    # and on_audio_up (barge_in_min_rms == 0.0, min_probe_windows == 20, score == 0.08):
    session.reset_utterance()
    verify_seen.clear()
    # (a) Post-onset quiet lead-in (10 frames @ 600 RMS) after 25 preroll frames:
    # - With 25 loud owner frames (>= 16000 B), verify_utt starts at fg_start (owner only).
    quiet_post_onset = _const_frame(600)
    vad.default_speech = False
    frame_box[0] = bg_video_frame
    for i in range(25):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=700 + i, opus_frame=b"f"))
    vad.default_speech = True
    frame_box[0] = quiet_post_onset
    for i in range(10):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=730 + i, opus_frame=b"f"))
    frame_box[0] = owner_frame
    for i in range(25):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=745 + i, opus_frame=b"f"))
    await session._finalize_utterance()
    assert verify_seen == [owner_frame * 25]

    # - With 18 loud owner frames (< 16000 B) after 10 quiet post-onset frames (28 >= 25),
    #   verify_utt falls back to utt[onset_offset:speech_end] (10 quiet + 18 owner, NO preroll!).
    session.clear_thinking()
    verify_seen.clear()
    vad.default_speech = False
    frame_box[0] = bg_video_frame
    for i in range(25):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=780 + i, opus_frame=b"f"))
    vad.default_speech = True
    frame_box[0] = quiet_post_onset
    for i in range(10):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=810 + i, opus_frame=b"f"))
    frame_box[0] = owner_frame
    for i in range(18):
        await session.on_audio_up(voice_pb2.AudioUp(node="laptop", seq=825 + i, opus_frame=b"f"))
    await session._finalize_utterance()
    assert verify_seen == [(quiet_post_onset * 10) + (owner_frame * 18)]

    # - Zero utt_peak_rms on direct _finalize_utterance preserves existing _owner_rms_ema:
    prev_ema = session._owner_rms_ema
    assert prev_ema > 0.0
    session._utt_active = True
    session._utt_barge_verified = False
    session._utt_onset_offset = 0
    session._utt_peak_rms = 0.0
    session._utt_pcm = bytearray(owner_frame * 25)
    session._utt_speech_bytes = len(session._utt_pcm)
    await session._finalize_utterance()
    assert session._owner_rms_ema == prev_ema

    # (b) play_text clears _utt_onset_offset, respects 19 vs 20 min_probe_windows, score==0.08
    # strict (<0.08 preserves buffer), and barge_in_min_rms==0.0 disables adaptive RMS gate:
    session._utt_onset_offset = 1280
    barge_seen.clear()
    play2 = asyncio.create_task(
        session.play_text("Проверка граничных условий перебивания.", down.append)
    )
    for _ in range(100):
        if session._playing:
            break
        await asyncio.sleep(0.001)
    assert session._utt_onset_offset == 0

    session._barge_in_min_rms = 0.0

    def barge_008(pcm: bytes) -> tuple[bool, float]:
        barge_seen.append(pcm)
        return False, 0.08

    session._verify_barge_speaker = barge_008
    vad.default_speech = True
    frame_box[0] = _const_frame(100)
    for i in range(19):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=900 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
    assert len(barge_seen) == 0  # 19 < 20 min_probe_windows -> not probed yet!
    await session.on_audio_up(
        voice_pb2.AudioUp(
            node="laptop",
            epoch=session.epoch,
            seq=919,
            ack_down_seq=session.sent_seq,
            opus_frame=b"f",
        )
    )
    assert len(barge_seen) == 1  # frame 20 probes!
    assert len(session._speech_pcm) == 20 * 640  # score == 0.08 is NOT < 0.08 -> not evicted!
    session.cancel_playback()
    await play2

    # (b2) Post-playback unacked tail & reverb echo guard (_echo_guard_until_ms):
    # Synthesize 30 frames (3 clauses * 10 <= 50 credit) while client only acks seq + 5:
    syn_short = FakeSynthesizer(frames_per_call=10)
    session._synthesizer = syn_short
    session._barge_in_min_rms = 550.0
    vad.default_speech = False
    down.clear()
    base_seq = session.sent_seq
    play_echo = asyncio.create_task(
        session.play_text("Да, конечно, давай проверим, что нужно.", down.append)
    )
    session._utt_preroll.append(loud_foreign_frame)
    for _ in range(200):
        if play_echo.done():
            break
        await clock.advance(20)
        await asyncio.sleep(0.002)
    await play_echo
    assert session._playing is False
    assert len(session._utt_preroll) == 0
    assert session._last_play_text == "Да, конечно, давай проверим, что нужно."
    expected_unacked_ms = (session.sent_seq - session.ack_down_seq) * 20.0
    assert expected_unacked_ms == 600.0
    assert session._echo_guard_until_ms == clock.now_ms() + expected_unacked_ms + 1800.0
    # Unacked speaker tail (< 16000 B: 18 frames = 11520 B) of foreign TTS bleed is checked by
    # half_duplex_verifier and silently dropped to HUD_PHASE_IDLE WITHOUT "Voice filtered" text!
    utt_before_echo = len(utterances)
    vad.default_speech = True
    frame_box[0] = loud_foreign_frame
    for i in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=950 + i,
                ack_down_seq=base_seq + 5,
                opus_frame=b"f",
            )
        )
    await session._finalize_utterance()
    assert len(utterances) == utt_before_echo
    assert down[-1].hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert down[-1].hud.status_text == ""
    # Even if marginal score (< 0.42) slips through verifier (or verify_speaker is None),
    # morphological stem echo ("Проверить." vs "проверим") is dropped during _echo_guard_until_ms,
    # whereas >= 0.42 single-clause owner passes and mixed echo+owner strips leading echo prefix!
    session._verify_speaker = lambda _p: (True, 0.419)
    rec.default_text = "Проверить."
    frame_box[0] = owner_frame
    for i in range(16):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=970 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
    await session._finalize_utterance()
    assert len(utterances) == utt_before_echo
    # Advancing clock checks tightened 1500 ms post-ack drain window:
    assert session._echo_guard_until_ms == clock.now_ms() + 1500.0
    # verify_speaker=None also drops full echo during _echo_guard_until_ms:
    session._verify_speaker = None
    for i in range(16):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=990 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
    await session._finalize_utterance()
    assert len(utterances) == utt_before_echo
    # Leading echo clause + breath filler ("Проверить. Oh.") drops completely to empty:
    session._verify_speaker = lambda _p: (True, 0.58)
    rec.default_text = "Проверить. Oh."
    for i in range(16):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=1010 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
    await session._finalize_utterance()
    assert len(utterances) == utt_before_echo
    # Leading echo clause + genuine owner speech ("Проверить. Говорю, отключайся давай.") strips
    # "Проверить." and delivers "Говорю, отключайся давай."!
    rec.default_text = "Проверить. Говорю, отключайся давай."
    for i in range(16):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=1030 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
    await session._finalize_utterance()
    await asyncio.sleep(0)
    assert utterances[-1] == "Говорю, отключайся давай."
    session.clear_thinking()
    # Exact boundary score == 0.42 is NOT < 0.42 -> single-clause owner repetition passes!
    session._verify_speaker = lambda _p: (True, 0.42)
    rec.default_text = "Проверить."
    for i in range(16):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=1050 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
    await session._finalize_utterance()
    await asyncio.sleep(0)
    assert utterances[-1] == "Проверить."
    session.clear_thinking()
    await clock.advance(1500)
    session._verify_speaker = half_duplex_verifier
    assert await session._check_utterance_speaker(b"x" * 100, b"x" * 100, 100, True) == (
        False,
        False,
        0.0,
    )
    session._verify_speaker = None
    assert await session._check_utterance_speaker(b"x" * 100, b"x" * 100, 100, True) == (
        True,
        False,
        1.0,
    )
    session._verify_speaker = half_duplex_verifier
    session._last_play_text = "x"
    session._echo_guard_until_ms = 999999.0
    session.hang_up()
    assert session._last_play_text == ""
    assert session._echo_guard_until_ms == 0.0

    # (c) Unconfirmed wake-word guard + 9600 B ("Утка здесь?") verification + _BREATH_FILLERS:
    rejected_count = [0]
    in_call_flag = [False]
    session._is_call_confirmed = lambda: in_call_flag[0]
    session._on_speaker_rejected = lambda: (
        rejected_count.__setitem__(0, rejected_count[0] + 1) or True
    )
    session._verify_barge_speaker = barge_verifier
    barge_mode[0] = "owner"
    # - < 9600 B (14 frames = 8960 B) unconfirmed wake blip -> rejected immediately!
    utterances_before = len(utterances)
    session._utt_active = True
    session._utt_pcm = bytearray(owner_frame * 14)  # 8960 B < 9600 B
    session._utt_speech_bytes = len(session._utt_pcm)
    await session._finalize_utterance()
    assert rejected_count[0] == 1
    assert len(utterances) == utterances_before
    # - 9600..15999 B (19 frames = 12160 B "Утка здесь?"!) unconfirmed wake clip -> verified!
    #   If transcription is breath filler "Oh.", unconfirmed wake still rejects and closes mic!
    rec.default_text = "Oh."
    session._utt_active = True
    session._utt_pcm = bytearray(owner_frame * 19)
    session._utt_speech_bytes = len(session._utt_pcm)
    await session._finalize_utterance()
    assert rejected_count[0] == 2
    assert len(utterances) == utterances_before
    # - 19 frames (12160 B) "Утка здесь?" with real text passes verification and triggers turn!
    rec.default_text = "Утка здесь?"
    session._utt_active = True
    session._utt_pcm = bytearray(owner_frame * 19)
    session._utt_speech_bytes = len(session._utt_pcm)
    await session._finalize_utterance()
    await asyncio.sleep(0)
    assert utterances[-1] == "Утка здесь?"
    session.clear_thinking()
    # - >= 16000 B preroll+post-onset wake clip where post-onset < 9600 B uses full wake_probe:
    verify_seen.clear()
    rec.default_text = "привет"
    session._utt_active = True
    session._utt_onset_offset = 14 * 640
    session._utt_pcm = bytearray(
        owner_frame * 26
    )  # total 16640 >= 16000, post-onset 12 frames = 7680 B < 9600 B
    session._utt_speech_bytes = len(session._utt_pcm)
    await session._finalize_utterance()
    await asyncio.sleep(0)
    assert verify_seen == [owner_frame * 26]
    assert utterances[-1] == "привет"

    # Direct boundary checks on _check_utterance_speaker (9598 vs 9600, echo_guarded vs wake,
    # and confirmed short clip returning verified_owner=False):
    assert await session._check_utterance_speaker(b"x" * 9598, b"x" * 4000, 9598, True) == (
        False,
        False,
        0.0,
    )
    assert await session._check_utterance_speaker(owner_frame * 15, b"x" * 4000, 9600, True) == (
        True,
        True,
        0.46,
    )
    assert await session._check_utterance_speaker(
        owner_frame * 20, b"x" * 9598, 12800, False, True
    ) == (False, False, 0.0)
    assert await session._check_utterance_speaker(
        owner_frame * 20, owner_frame * 15, 12800, False, True
    ) == (True, True, 0.46)
    assert await session._check_utterance_speaker(owner_frame * 20, b"x" * 4000, 12800, False) == (
        True,
        False,
        0.0,
    )


async def test_calculator_number_echo_barge_in_suppression_and_owner_override() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(
        responses=[
            "144 умножить на 89 результат равен 12 816",
            "двенадцать тысяч восемьсот",
            "И посчитал, что 44.",
            "12 816",
            "12 008",
            "сто сорок четыре умножить",
            "Переумножить на 89.",
            "15 816.",
            "Стоп!",
            "стоп подожди",
        ]
    )
    syn = FakeSynthesizer(frames_per_call=120)
    vad = FakeVad(default_speech=True)
    turn = FakeTurnDetector(complete=True)
    telemetry: list[voice_pb2.TelemetryEvent] = []
    down: list[voice_pb2.AudioDown] = []
    scores = iter(
        [
            (True, 0.211),  # frame 20 (< 22400 B -> deferred before STT!)
            (True, 0.194),  # frame 28 (< 22400 B -> deferred before STT!)
            (True, 0.211),  # frame 36 (23040 B >= 22400 -> STT #1)
            (True, 0.211),  # frame 44 (STT #2)
            (True, 0.211),  # frame 52 (STT #3)
            (True, 0.211),  # frame 60 (STT #4)
            (True, 0.211),  # frame 68 (STT #5)
            (
                True,
                0.211,
            ),  # frame 76 (48640 > 48000 -> STT #6, trims to 48000 & sets trimmed=True!)
            (True, 0.415),  # frame 84 (53120 > 48000 -> STT #7 left-cut "Переумножить на 89.")
            (True, 0.211),  # frame 92 (53120 > 48000 -> STT #8 left-cut "15 816.")
            (True, 0.25),  # play 2 frame 20 (< 22400 -> deferred)
            (True, 0.25),  # play 2 silence frame 3 ("Стоп!" over "Стоимость..." -> commits!)
            (True, 0.25),  # play 3 frame 20 (< 22400 -> deferred)
            (True, 0.25),  # play 3 frame 28 (< 22400 -> deferred)
            (True, 0.25),  # play 3 frame 36 (>= 22400 "стоп подожди" -> commits!)
        ]
    )

    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_barge_speaker=lambda _pcm: next(scores),
        emit_fn=down.append,
        emit_telemetry=telemetry.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=800,
    )
    loud_pcm = (2500).to_bytes(2, "little", signed=True) * 320
    session._opus_decoder.decode = lambda _f: loud_pcm  # type: ignore[method-assign]

    tts_text = "Я открыл калькулятор и посчитал 144 умножить на 89. Результат равен 12816."
    play_task = asyncio.create_task(session.play_text(tts_text, down.append))
    for _ in range(180):
        if session.sent_seq >= 125:
            break
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=0,
                ack_down_seq=session.sent_seq,
            )
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)
    assert session.sent_seq >= 125

    # 92 continuous speech frames:
    # - frames 20 & 28 defer STT (< 22400 B at score < 0.35),
    # - frames 36..68 retain full context <= 48000 B (_barge_echo_trimmed is False),
    # - frames 76, 84, 92 cap _speech_pcm at 48000 B (1.5s) and absorb left-cut syllables!
    for i in range(92):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=i + 1,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
        await clock.advance(20)
        if i in (19, 27):
            assert len(rec.calls) == 0
        elif i == 35:
            assert len(rec.calls) == 1
            assert session._barge_echo_trimmed is False
            assert len(session._speech_pcm) == 36 * 640
        elif i in (75, 83, 91):
            assert session._barge_echo_trimmed is True
            assert len(session._speech_pcm) == 48000
    assert session._playing is True
    assert len(rec.calls) == 8

    vad.default_speech = False
    for _ in range(150):
        if play_task.done():
            break
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=150,
                ack_down_seq=session.sent_seq,
            )
        )
        await clock.advance(20)
        await asyncio.sleep(0.001)
    played = await _finish_play(session, play_task, interrupted=False)
    assert played == tts_text
    barge_ver_events = [ev for ev in telemetry if ev.name == "barge_in_speaker_verified"]
    assert len(barge_ver_events) == 10
    assert all(ev.ok is True for ev in barge_ver_events)
    assert not any(ev.name == "barge_in_committed" for ev in telemetry)

    # Play 2: Short "Стоп!" (20 frames = 12800 B + 3 silence frames) over "Стоимость составила..."
    # at score=0.25 MUST NOT match "сто"/"стоит"/"стоимость" and commits immediately on pause!
    telemetry.clear()
    down.clear()
    vad.default_speech = True
    cost_text = "Стоимость составила 15 480 рублей, это стоит 144 рубля."
    play_cost = asyncio.create_task(session.play_text(cost_text, down.append))
    for _ in range(100):
        if session._playing:
            break
        await asyncio.sleep(0.001)
    assert session._barge_echo_trimmed is False
    for i in range(20):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=200 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
        await clock.advance(20)
    assert session._playing is True
    vad.default_speech = False
    for i in range(3):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=225 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
        await clock.advance(20)
    await _finish_play(session, play_cost, interrupted=True)
    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down)

    # Play 3: Continuous owner "стоп подожди" over TTS at score=0.25 commits right at 36 frames!
    telemetry.clear()
    down.clear()
    vad.default_speech = True
    play_task3 = asyncio.create_task(session.play_text(tts_text, down.append))
    for _ in range(100):
        if session._playing:
            break
        await asyncio.sleep(0.001)
    for i in range(36):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=session.epoch,
                seq=300 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=b"f",
            )
        )
        await clock.advance(20)
    await _finish_play(session, play_task3, interrupted=True)
    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down)
    assert any(ev.name == "barge_in_committed" and ev.ok is True for ev in telemetry)
