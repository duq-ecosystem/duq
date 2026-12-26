from __future__ import annotations

import asyncio

from duq_voice.gen.duq.voice.v1 import voice_pb2
from duq_voice.grpc_server import StreamHub
from duq_voice.session import BareVoiceSession
from duq_voice.speech import encode_opus_frame
from tests.conftest import FakeClock, FakeRecognizer, FakeSynthesizer, FakeTurnDetector, FakeVad


# Pipeline: Voice session emits HudState across listening, thinking, speaking, barge-in, and idle
async def test_hud_telemetry_pipeline() -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="Как дела?")
    syn = FakeSynthesizer(frames_per_call=3)
    vad = FakeVad()
    turn = FakeTurnDetector(complete=True)
    down_events: list[voice_pb2.AudioDown] = []
    utterances: list[str] = []

    async def on_utterance(text: str) -> None:
        utterances.append(text)

    session = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        on_user_utterance=on_utterance,
        emit_fn=down_events.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    frame = encode_opus_frame(b"\x00\x00" * 320)
    # 1. Speech onset -> HUD_PHASE_LISTENING
    vad.speech_flags.append(True)
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", epoch=1, seq=1, opus_frame=frame))
    assert any(
        e.HasField("hud") and e.hud.phase == voice_pb2.HUD_PHASE_LISTENING for e in down_events
    )

    # 2. Silence >= 200ms -> transcribed -> HUD_PHASE_THINKING with user_text
    down_events.clear()
    for seq in range(2, 14):
        vad.speech_flags.append(False)
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=seq, opus_frame=frame)
        )
    await asyncio.sleep(0)
    assert utterances == ["Как дела?"]
    assert any(
        e.HasField("hud")
        and e.hud.phase == voice_pb2.HUD_PHASE_THINKING
        and e.hud.user_text == "Как дела?"
        for e in down_events
    )

    # 3. Empty transcription -> HUD_PHASE_IDLE
    down_events.clear()
    rec.default_text = ""
    vad.speech_flags.append(True)
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", epoch=1, seq=20, opus_frame=frame))
    for seq in range(21, 33):
        vad.speech_flags.append(False)
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=seq, opus_frame=frame)
        )
    assert any(e.HasField("hud") and e.hud.phase == voice_pb2.HUD_PHASE_IDLE for e in down_events)

    # 4. play_text -> HUD_PHASE_SPEAKING with assistant_text -> HUD_PHASE_IDLE on completion
    down_events.clear()
    play_task = asyncio.create_task(session.play_text("Отлично, работаем!", down_events.append))
    for _ in range(20):
        if play_task.done():
            break
        await clock.advance(25)
        await asyncio.sleep(0.001)
    await play_task
    assert any(
        e.HasField("hud")
        and e.hud.phase == voice_pb2.HUD_PHASE_SPEAKING
        and "Отлично, работаем!" in e.hud.assistant_text
        for e in down_events
    )
    assert any(
        e.HasField("hud")
        and e.hud.phase == voice_pb2.HUD_PHASE_IDLE
        and "Отлично, работаем!" in e.hud.assistant_text
        for e in down_events
    )

    # 5. Barge-in CONTROL_CLEAR -> HUD_PHASE_LISTENING
    down_events.clear()
    session._playing = True
    await session._commit_barge_in()
    assert any(
        e.control == voice_pb2.CONTROL_CLEAR
        and e.HasField("hud")
        and e.hud.phase == voice_pb2.HUD_PHASE_LISTENING
        for e in down_events
    )

    # 6. StreamHub BrainCommand(stop_mic=True, status_text=...) -> CONTROL_STOP_MIC + HUD_PHASE_IDLE
    hub = StreamHub(
        recognizer=rec,
        synthesizer=syn,
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: FakeTurnDetector(),
    )
    conn = hub.register("laptop")
    hub.play_brain_command(
        voice_pb2.BrainCommand(
            turn_id="t1", node="laptop", stop_mic=True, status_text="Выполняю задачу"
        )
    )
    stop_msg = conn.down_queue.get_nowait()
    assert stop_msg.control == voice_pb2.CONTROL_STOP_MIC
    assert stop_msg.HasField("hud")
    assert stop_msg.hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert stop_msg.hud.status_text == "Выполняю задачу"

    # 7. Delegated status-only BrainCommand -> HUD_PHASE_THINKING without playback_finished
    brain_q = hub.attach_brain()
    hub.play_brain_command(
        voice_pb2.BrainCommand(turn_id="t2", node="laptop", status_text="Проверяю календарь")
    )
    status_msg = conn.down_queue.get_nowait()
    assert status_msg.HasField("hud")
    assert status_msg.hud.phase == voice_pb2.HUD_PHASE_THINKING
    assert status_msg.hud.status_text == "Проверяю календарь"
    assert brain_q.empty()
