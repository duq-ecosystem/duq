from __future__ import annotations

import asyncio
import time

from duq_voice.gen.duq.voice.v1 import voice_pb2
from duq_voice.grpc_server import StreamHub
from duq_voice.session import BareVoiceSession, _default_now_ms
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

    # 2. Silence >= 700ms -> transcribed -> HUD_PHASE_THINKING with user_text
    down_events.clear()
    for seq in range(2, 37):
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

    # 3. Empty transcription while thinking preserves Thinking; once cleared -> HUD_PHASE_IDLE
    down_events.clear()
    rec.default_text = ""
    vad.speech_flags.append(True)
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", epoch=1, seq=20, opus_frame=frame))
    for seq in range(21, 56):
        vad.speech_flags.append(False)
        await session.on_audio_up(
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=seq, opus_frame=frame)
        )
    assert down_events == []
    session.clear_thinking()
    vad.speech_flags.append(True)
    await session.on_audio_up(voice_pb2.AudioUp(node="laptop", epoch=1, seq=57, opus_frame=frame))
    for seq in range(58, 93):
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

    # 8. played_text_for_ack, empty play_text, cancel_playback, and unknown node are handled cleanly
    assert session.played_text_for_ack(0) == ""
    assert session.played_text_for_ack(1) == "Отлично, работаем!"
    session.sent_seq = 0
    await session.play_text("", down_events.append)
    assert session.sent_seq == 0

    session2 = BareVoiceSession(
        node="laptop",
        recognizer=rec,
        synthesizer=FakeSynthesizer(frames_per_call=8),
        vad=vad,
        turn_detector=turn,
        emit_fn=down_events.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=40,
        rtt_ms=0.0,
    )
    cancel_task = asyncio.create_task(
        session2.play_text("Первая фраза. Вторая фраза.", down_events.append)
    )
    await asyncio.sleep(0.001)
    session2.cancel_playback()
    await clock.advance(50)
    await cancel_task
    assert session2.last_interrupted is True
    assert session2.played_text_for_ack(1) == "Первая фраза."
    assert session2.played_text_for_ack(100) == "Первая фраза."

    # ack_down_seq advances pacing
    await session2.on_audio_up(
        voice_pb2.AudioUp(node="laptop", epoch=1, seq=1, ack_down_seq=5, opus_frame=frame)
    )
    assert session2.ack_down_seq == 5

    # Unknown node / empty command do not raise or enqueue when not thinking;
    # when session._thinking is True, empty non-status BrainCommand resets HUD to IDLE.
    hub.play_brain_command(voice_pb2.BrainCommand(turn_id="t3", node="missing", text="hello"))
    hub.play_brain_command(voice_pb2.BrainCommand(turn_id="t4", node="laptop"))
    assert conn.down_queue.empty()
    conn.session._thinking = True
    hub.play_brain_command(voice_pb2.BrainCommand(turn_id="t5", node="laptop"))
    assert conn.session._thinking is False
    idle_msg = conn.down_queue.get_nowait()
    assert idle_msg is not None
    assert idle_msg.HasField("hud") and idle_msg.hud.phase == voice_pb2.HUD_PHASE_IDLE

    # 9. Default init fields, _default_now_ms, reset_utterance, two-clause spans, and barge-in state
    assert abs(_default_now_ms() - time.monotonic() * 1000.0) < 500.0
    s_def = BareVoiceSession(node="n", recognizer=rec, synthesizer=syn, vad=vad, turn_detector=turn)
    assert s_def.rtt_margin_ms == 1200
    assert s_def.rtt_ms == 0.0
    assert s_def.ack_down_seq == 0
    assert s_def.last_interrupted is False
    assert s_def._thinking is False
    assert s_def._speech_windows == 0
    assert s_def._utt_silence_ms == 0.0
    assert s_def.played_text_for_ack(-1) == ""
    assert s_def.played_text_for_ack(5) == ""

    s_def._utt_active = True
    s_def._thinking = True
    s_def._utt_barge_verified = True
    s_def._utt_pcm.extend(b"12")
    s_def._utt_silence_ms = 80.0
    s_def.reset_utterance()
    assert s_def._utt_active is False
    assert s_def._thinking is False
    assert s_def._utt_barge_verified is False
    assert len(s_def._utt_pcm) == 0
    assert s_def._utt_silence_ms == 0.0

    two_events: list[voice_pb2.AudioDown] = []
    s_two = BareVoiceSession(
        node="n",
        recognizer=rec,
        synthesizer=FakeSynthesizer(frames_per_call=3),
        vad=vad,
        turn_detector=turn,
        emit_fn=two_events.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )
    t_two = asyncio.create_task(
        s_two.play_text(
            "Первое длинное предложение! Второе длинное предложение.", two_events.append
        )
    )
    for _ in range(30):
        if t_two.done():
            break
        await clock.advance(25)
        await asyncio.sleep(0.001)
    await t_two
    assert s_two._playing is False
    assert s_two.last_interrupted is False
    assert s_two._clause_spans[0].start_seq == 1
    assert s_two._clause_spans[0].end_seq == 3
    assert s_two._clause_spans[1].start_seq == 4
    assert s_two._clause_spans[1].end_seq == 6
    assert s_two.played_text_for_ack(3) == "Первое длинное предложение!"
    assert s_two.played_text_for_ack(4) == "Первое длинное предложение! Второе длинное предложение."

    assert session2._playing is False
    assert not any(
        e.HasField("hud") and e.hud.phase == voice_pb2.HUD_PHASE_IDLE
        for e in down_events
        if e.node == "laptop" and e.epoch == 2
    )

    s_def._playing = True
    s_def._thinking = True
    s_def._speech_pcm.extend(b"\x01\x02")
    s_def._utt_silence_ms = 60.0
    s_def._speech_windows = 3
    await s_def._commit_barge_in()
    assert s_def._thinking is False
    assert s_def._utt_active is True
    assert s_def._utt_barge_verified is True
    assert bytes(s_def._utt_pcm) == b"\x01\x02"
    assert s_def._utt_silence_ms == 0.0
    assert s_def._speech_windows == 0
