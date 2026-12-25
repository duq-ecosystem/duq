from __future__ import annotations

import asyncio

from duq_voice.gen.duq.voice.v1 import voice_pb2
from duq_voice.session import BareVoiceSession, WakeArbiter
from duq_voice.speech import encode_opus_frame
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

    # Inject 3 speech windows (96 ms) followed by silence (100 ms cough total)
    silence_frame = encode_opus_frame(b"\x00\x00" * 320)
    for _ in range(3):
        vad.speech_flags.append(True)
        await session.on_audio_up(
            voice_pb2.AudioUp(
                node="desk", epoch=1, seq=1, opus_frame=silence_frame, ack_down_seq=len(down_events)
            )
        )
        await clock.advance(32)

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
    for i in range(8):  # 8 * 32 ms = 256 ms >= 240 ms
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
    for i in range(8):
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

    for i in range(10):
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
