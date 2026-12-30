from __future__ import annotations

import asyncio
import logging

from duq_voice.gen.duq.voice.v1 import voice_pb2
from duq_voice.session import BareVoiceSession, WakeArbiter
from duq_voice.speech import encode_opus_frame, pcm_to_opus_frames
from tests.conftest import FakeClock, FakeRecognizer, FakeSynthesizer, FakeTurnDetector, FakeVad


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
    assert voice_pb2.CONTROL_HOLD in controls
    assert voice_pb2.CONTROL_RESUME in controls
    assert voice_pb2.CONTROL_CLEAR not in controls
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
    for i in range(13):  # 12 * 32 ms = 384 ms >= 360 ms on 13th frame
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=speech_frame, ack_down_seq=10
            )
        )
        await clock.advance(32)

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
    for i in range(13):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=speech_frame, ack_down_seq=1
            )
        )
        await clock.advance(32)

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
    assert voice_pb2.CONTROL_HOLD in controls
    assert voice_pb2.CONTROL_RESUME in controls
    assert voice_pb2.CONTROL_CLEAR not in controls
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
    assert voice_pb2.CONTROL_HOLD in controls
    assert voice_pb2.CONTROL_RESUME in controls
    assert voice_pb2.CONTROL_CLEAR not in controls
    assert session.last_interrupted is False


async def test_barge_in_min_rms_ignores_low_energy_post_aec_echo_and_accepts_loud_human() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="Спасибо.")
    syn = FakeSynthesizer(frames_per_call=40)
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
    assert voice_pb2.CONTROL_RESUME in controls
    assert voice_pb2.CONTROL_CLEAR not in controls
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

    # _is_echo_or_empty edge cases
    assert session._is_echo_or_empty("да") is False  # _current_play_text == ""
    session._current_play_text = "Привет, Денис! Рад слышать."
    assert session._is_echo_or_empty("") is True
    assert session._is_echo_or_empty("я") is True
    assert session._is_echo_or_empty("да") is False
    assert session._is_echo_or_empty("прив дени") is True
    assert session._is_echo_or_empty("я прив") is True
    assert session._is_echo_or_empty("приветствуйте") is True
    assert session._is_echo_or_empty("стоп хватит") is False
    session._current_play_text = "Да ок"
    assert session._is_echo_or_empty("давай") is False
    session._current_play_text = ""

    # No-op when not active and on empty opus_frame
    await session._finalize_utterance()
    assert rec.calls == []
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", epoch=1, seq=0, opus_frame=b""))
    assert session._utt_active is False
    session._resume_held_playback()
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

    # Trigger _finalize_utterance via 2200 ms silence (110 silence frames)
    vad.default_speech = False
    for i in range(110):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=100 + i, opus_frame=speech_frame)
        )
        if not session._utt_active:
            break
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

    # 2. 1 loud echo spike + 8 quiet echo frames must reset at frame 6 with ZERO CONTROL_HOLD.
    vad.default_speech = True
    await session.on_audio_up(
        voice_pb2.AudioUp(
            node="laptop", epoch=1, seq=68, ack_down_seq=session.sent_seq, opus_frame=speech_frame
        )
    )
    for i in range(8):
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
    for i in range(3):  # 3 quiet preroll frames (60 ms)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=1,
                seq=77 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=quiet_frame,
            )
        )
    vad.default_speech = True
    # 1 loud vowel onset frame -> 5 capped preroll frames (2 from echo reset + 3 quiet) + 1 onset
    await session.on_audio_up(
        voice_pb2.AudioUp(
            node="laptop", epoch=1, seq=80, ack_down_seq=session.sent_seq, opus_frame=speech_frame
        )
    )
    assert len(session._speech_pcm) == 6 * 640
    # Next 17 frames have quiet consonant gaps <= 4 frames between loud vowel frames.
    for i in range(17):
        frame = speech_frame if i % 4 == 3 else quiet_frame
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="laptop",
                epoch=1,
                seq=81 + i,
                ack_down_seq=session.sent_seq,
                opus_frame=frame,
            )
        )
    await asyncio.sleep(0.01)
    await play_task
    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down)
    assert session._utt_active is True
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


async def test_pipeline_denoiser_and_snr_gate_reject_music_and_commit_speech(caplog) -> None:
    import logging

    caplog.set_level(logging.INFO, logger="duq_voice")
    clock = FakeClock()
    rec = FakeRecognizer(
        responses=[
            "тихий голос телефона",
            "да",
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

    class _AttenuatingDenoiser:
        def __init__(self) -> None:
            self.calls = 0
            self.resets = 0

        def denoise_frame(self, pcm_frame: bytes) -> bytes:
            self.calls += 1
            return pcm_frame

        def reset(self) -> None:
            self.resets += 1

    denoiser = _AttenuatingDenoiser()

    async def on_utt(text: str) -> None:
        utterances.append(text)

    down: list[voice_pb2.AudioDown] = []
    session = BareVoiceSession(
        node="phone",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        denoiser=denoiser,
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

    # 1. Real phone VOICE_COMMUNICATION (~220 RMS): 6 onset lag frames (vad=False) must NOT
    # self-poison _noise_rms, and the utterance commits cleanly.
    phone_frames = pcm_to_opus_frames(
        _square_pcm(20, 10) + _square_pcm(220, 6) + _square_pcm(220, 12) + _square_pcm(20, 40)
    )
    p_idx = 0
    for _ in range(16):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=p_idx + 1, opus_frame=phone_frames[p_idx])
        )
        p_idx += 1
    assert session._noise_rms < 90.0
    vad.default_speech = True
    for _ in range(12):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=p_idx + 1, opus_frame=phone_frames[p_idx])
        )
        p_idx += 1
    assert session._utt_active is True
    vad.default_speech = False
    for _ in range(40):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=p_idx + 1, opus_frame=phone_frames[p_idx])
        )
        p_idx += 1
        await clock.advance(20)
    await asyncio.sleep(0.01)
    assert session._utt_active is False
    assert utterances == ["тихий голос телефона"]

    # 2. Short 1-word reply ("да") whose vowel peak (~180 RMS) occurred in the 100 ms preroll
    # before VAD flipped True on a trailing 45 RMS syllable decay still triggers onset.
    short_word_frames = pcm_to_opus_frames(
        _square_pcm(180, 3) + _square_pcm(45, 4) + _square_pcm(20, 40)
    )
    vad.default_speech = False
    for i in range(3):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=90 + i, opus_frame=short_word_frames[i])
        )
    vad.default_speech = True
    for i in range(3, 7):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=90 + i, opus_frame=short_word_frames[i])
        )
    assert session._utt_active is True
    vad.default_speech = False
    for i in range(7, 47):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=90 + i, opus_frame=short_word_frames[i])
        )
        await clock.advance(20)
    await asyncio.sleep(0.01)
    assert session._utt_active is False
    assert utterances == ["тихий голос телефона", "да"]

    # 3. Continuous background music (140 warmup frames @ 500 RMS) + music with vocals (vad=True):
    # opens ZERO utterances and crosses 250-frame diagnostic window cleanly.
    listen_frames = pcm_to_opus_frames(
        _square_pcm(500, 140)
        + _square_pcm(500, 60)
        + _square_pcm(1800, 8)
        + _square_pcm(350, 3)
        + _square_pcm(1800, 8)
        + _square_pcm(500, 46)
    )
    idx = 0
    for _ in range(140):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=idx + 1, opus_frame=listen_frames[idx])
        )
        idx += 1
    vad.default_speech = True
    for _ in range(60):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=idx + 1, opus_frame=listen_frames[idx])
        )
        idx += 1
        await clock.advance(20)
    assert session._utt_active is False
    assert utterances == ["тихий голос телефона", "да"]
    assert 420.0 < session._noise_rms < 550.0

    # 4. User speaks near-field (1800 RMS) over playing music, then stops while music continues.
    for _ in range(19):
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=idx + 1, opus_frame=listen_frames[idx])
        )
        idx += 1
    assert session._utt_active is True
    for i in range(46):
        vad.default_speech = i % 4 != 1
        await session.on_audio_up(
            voice_pb2.AudioUp(node="phone", epoch=1, seq=idx + 1, opus_frame=listen_frames[idx])
        )
        idx += 1
        await clock.advance(20)
    await asyncio.sleep(0.01)
    assert session._utt_active is False
    assert utterances == ["тихий голос телефона", "да", "сколько времени"]

    # 5. During assistant playback over music:
    # (a) music swells at 600 RMS (< noise_rms * 2.0) -> ZERO CONTROL_HOLD/CLEAR;
    # (b) breath/thump filler "Oh." at 1800 RMS -> holds then resumes (CONTROL_RESUME, no CLEAR);
    # (c) real user barge-in "стой хватит" at 1800 RMS -> interrupts cleanly (CONTROL_CLEAR)!
    barge_frames = pcm_to_opus_frames(
        _square_pcm(600, 15) + _square_pcm(1800, 18) + _square_pcm(1800, 18)
    )
    vad.default_speech = True
    play_task = asyncio.create_task(
        session.play_text("Сейчас ровно восемь часов вечера, Денис.", down.append)
    )
    for _ in range(50):
        if session._playing:
            break
        await asyncio.sleep(0.001)
    assert session._playing is True

    b_idx = 0
    for _ in range(15):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="phone",
                epoch=1,
                seq=500 + b_idx,
                ack_down_seq=session.sent_seq,
                opus_frame=barge_frames[b_idx],
            )
        )
        b_idx += 1
        await clock.advance(20)
    assert not any(e.control in (voice_pb2.CONTROL_HOLD, voice_pb2.CONTROL_CLEAR) for e in down)

    # Breath filler "Oh." -> HOLD then RESUME without interrupting playback.
    for _ in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="phone",
                epoch=1,
                seq=500 + b_idx,
                ack_down_seq=session.sent_seq,
                opus_frame=barge_frames[b_idx],
            )
        )
        b_idx += 1
        await clock.advance(20)
    assert session._playing is True
    assert any(e.control == voice_pb2.CONTROL_RESUME for e in down)
    assert not any(e.control == voice_pb2.CONTROL_CLEAR for e in down)

    # Real user barge-in "стой хватит" -> CLEAR!
    for _ in range(18):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="phone",
                epoch=1,
                seq=500 + b_idx,
                ack_down_seq=session.sent_seq,
                opus_frame=barge_frames[b_idx],
            )
        )
        b_idx += 1
        await clock.advance(20)
    await play_task
    assert session.last_interrupted is True
    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down)

    session.reset_utterance()
    assert denoiser.resets == 1
    assert vad.resets == 1
    assert len(session._utt_preroll_rms) == 0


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
    for i in range(13):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk",
                epoch=1,
                seq=i + 1,
                opus_frame=speech_frame,
                ack_down_seq=5,  # still in clause 1 (frames 1..20)
            )
        )
        await clock.advance(32)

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


# Pipeline: Voiced raw speaker check trims silence and emits mismatch status
async def test_pipeline_voiced_raw_speaker_check_trims_silence_and_emits_mismatch_status() -> None:
    class _CrossMicDenoiser:
        def denoise_frame(self, pcm_s16le: bytes) -> bytes:
            # Shifts denoised samples negative to simulate spectral resynthesis shift.
            return b"\xf0\xff" * (len(pcm_s16le) // 2)

        def reset(self) -> None:
            pass

    class _CrossMicVerifier:
        def __init__(self) -> None:
            self.calls: list[bytes] = []

        def verify(self, pcm_s16le: bytes) -> tuple[bool, float]:
            self.calls.append(pcm_s16le)
            # Raw voiced owner frames start with +2048 (0x00, 0x08); denoised are negative.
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
    denoiser = _CrossMicDenoiser()
    verifier = _CrossMicVerifier()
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
        denoiser=denoiser,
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
    assert down_events[-1].hud.phase == voice_pb2.HUD_PHASE_THINKING

    # 2. Foreign speaker fails raw & denoised verification; HUD shows mismatch status.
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
    assert len(verifier.calls) == 2
    assert down_events[-1].hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert down_events[-1].hud.status_text == "Voice filtered (speaker mismatch)"

    # 3. Exact 16000-byte candidate boundaries, denoised fallback, and utt fallback.
    raw_16k = b"\x00\x02" * 8000
    den_16k_match = b"\x00\x08" * 8000
    utt_18k = b"\x00\x08" * 9000
    verifier.calls.clear()
    assert session._verify_utterance_candidates(utt_18k, raw_16k, den_16k_match) == (True, 0.34)
    assert verifier.calls == [raw_16k, den_16k_match]

    verifier.calls.clear()
    assert session._verify_utterance_candidates(utt_18k, raw_16k, raw_16k) == (False, 0.11)
    assert verifier.calls == [raw_16k]

    verifier.calls.clear()
    assert session._verify_utterance_candidates(utt_18k, raw_16k[:-2], den_16k_match[:-2]) == (
        True,
        0.34,
    )
    assert verifier.calls == [utt_18k]

    # Exact 16000-byte _utt_voiced_raw_pcm is preferred over _utt_pcm for enrollment callback.
    enrolled_clips.clear()
    session._utt_active = True
    session._utt_pcm = bytearray(b"\x01\x00" * 8000)
    session._utt_voiced_raw_pcm = bytearray(den_16k_match)
    await session._finalize_utterance()
    await asyncio.sleep(0)
    assert enrolled_clips == [den_16k_match]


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
    assert voice_pb2.CONTROL_HOLD in controls
    assert voice_pb2.CONTROL_RESUME in controls
    assert voice_pb2.CONTROL_CLEAR not in controls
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
    # 24 frames = 15360 bytes (< 16000) and 460 ms (>= 360 ms): must stay held without verifying
    for i in range(24):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=speech_frame, ack_down_seq=10
            )
        )
        await clock.advance(20)

    mid_controls = [e.control for e in down_events if e.control != voice_pb2.CONTROL_UNSPECIFIED]
    assert voice_pb2.CONTROL_HOLD in mid_controls
    assert voice_pb2.CONTROL_RESUME not in mid_controls
    assert voice_pb2.CONTROL_CLEAR not in mid_controls
    assert verify_calls == []

    # 25th frame reaches exact 16000 bytes -> verifies and commits barge-in
    await session.on_audio_up(
        voice_pb2.AudioUp(node="desk", epoch=1, seq=25, opus_frame=speech_frame, ack_down_seq=10)
    )
    await clock.advance(20)

    await play_task

    controls = [e.control for e in down_events if e.control != voice_pb2.CONTROL_UNSPECIFIED]
    assert voice_pb2.CONTROL_CLEAR in controls
    assert verify_calls == [16000]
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
    # 20 speech frames: _speech_raw_pcm = 12800 (< 16000), _speech_pcm = 3200 + 12800 = 16000
    for i in range(20):
        vad.speech_flags.append(True)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=10 + i, opus_frame=speech_frame, ack_down_seq=10
            )
        )
        await clock.advance(20)

    await play_task

    assert any(e.control == voice_pb2.CONTROL_CLEAR for e in down_events)
    assert verify_calls == [16000]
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
    # 12 frames at 30ms -> elapsed_ms = 330.0 (< 360.0, < 18 frames) -> not committed yet
    for i in range(12):
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=i + 1, opus_frame=speech_frame, ack_down_seq=10
            )
        )
        await clock.advance(30)
    assert not any(e.control == voice_pb2.CONTROL_CLEAR for e in down_events)

    # 13th frame -> elapsed_ms = 360.0 (exact boundary) -> commits barge-in
    await session.on_audio_up(
        voice_pb2.AudioUp(node="desk", epoch=1, seq=13, opus_frame=speech_frame, ack_down_seq=10)
    )
    await clock.advance(30)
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

    # 8 speech frames = 5120 bytes (< 16000) -> CONTROL_HOLD, then silence -> resumes playback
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
    assert voice_pb2.CONTROL_HOLD in controls
    assert voice_pb2.CONTROL_RESUME in controls
    assert voice_pb2.CONTROL_CLEAR not in controls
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

    # 1. Trailing silence is trimmed at _utt_speech_bytes before passing to verifier
    speech_20k = b"\x10\x00" * 10000
    silence_20k = b"\x00\x00" * 10000
    session._utt_active = True
    session._utt_pcm = bytearray(speech_20k + silence_20k)
    session._utt_speech_bytes = len(speech_20k)
    session._utt_voiced_raw_pcm = bytearray()
    session._utt_voiced_pcm = bytearray()
    await session._finalize_utterance()
    assert verify_calls == [speech_20k]
    assert len(rec.calls) == 1

    # 2. Short speech (< 16000 bytes) skips speaker verification even when trailing silence >= 17600
    verify_calls.clear()
    rec.calls.clear()
    speech_8k = b"\x10\x00" * 4000
    session._utt_active = True
    session._utt_pcm = bytearray(speech_8k + silence_20k)
    session._utt_speech_bytes = len(speech_8k)
    session._utt_voiced_raw_pcm = bytearray(speech_8k)
    session._utt_voiced_pcm = bytearray(speech_8k)
    await session._finalize_utterance()
    assert verify_calls == []
    assert len(rec.calls) == 1


async def test_finalize_utterance_falls_back_to_voiced_raw_on_empty_stt() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(responses=["", "привет"])
    syn = FakeSynthesizer()
    vad = FakeVad()
    turn = FakeTurnDetector(complete=True)
    delivered: list[str] = []

    async def on_utterance(text: str) -> str:
        delivered.append(text)
        return ""

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_user_utterance=on_utterance,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )

    denoised_utt = b"\x01\x00" * 10000
    raw_voiced = b"\x10\x00" * 10000
    session._utt_active = True
    session._utt_pcm = bytearray(denoised_utt)
    session._utt_speech_bytes = len(denoised_utt)
    session._utt_voiced_raw_pcm = bytearray(raw_voiced)
    session._utt_voiced_pcm = bytearray(denoised_utt)
    await session._finalize_utterance()
    if session._reply_task is not None:
        await session._reply_task

    assert rec.calls == [denoised_utt, raw_voiced]
    assert delivered == ["привет"]

    # No second transcribe_pcm call when denoised utt already returns non-empty text
    rec.calls.clear()
    rec.responses = ["ок"]
    delivered.clear()
    session._utt_active = True
    session._utt_pcm = bytearray(denoised_utt)
    session._utt_speech_bytes = len(denoised_utt)
    session._utt_voiced_raw_pcm = bytearray(raw_voiced)
    session._utt_voiced_pcm = bytearray(denoised_utt)
    await session._finalize_utterance()
    if session._reply_task is not None:
        await session._reply_task

    assert rec.calls == [denoised_utt]
    assert delivered == ["ок"]
