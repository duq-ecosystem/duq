from __future__ import annotations

import asyncio
from pathlib import Path

import grpc
from grpc_health.v1 import health_pb2, health_pb2_grpc

from duq_voice.gen.duq.voice.v1 import voice_pb2, voice_pb2_grpc
from duq_voice.grpc_server import StreamHub, create_grpc_server
from duq_voice.speech import encode_ogg_opus, encode_opus_frame
from tests.conftest import FakeRecognizer, FakeSynthesizer, FakeTurnDetector, FakeVad


async def test_grpc_transcribe_synthesize_converse_and_health(tmp_path: Path) -> None:
    rec = FakeRecognizer(default_text="привет дук")
    syn = FakeSynthesizer(frames_per_call=3)
    hub = StreamHub(
        recognizer=rec,
        synthesizer=syn,
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: FakeTurnDetector(),
    )

    server, port = await create_grpc_server(
        addr="127.0.0.1:0",
        recognizer=rec,
        synthesizer=syn,
        hub=hub,
    )
    await server.start()
    try:
        async with grpc.aio.insecure_channel(
            f"127.0.0.1:{port}",
            options=[("grpc.enable_http_proxy", 0)],
        ) as channel:
            stub = voice_pb2_grpc.VoiceServiceStub(channel)
            health_stub = health_pb2_grpc.HealthStub(channel)

            # Health check
            h_resp = await health_stub.Check(health_pb2.HealthCheckRequest(service=""))
            assert h_resp.status == health_pb2.HealthCheckResponse.SERVING

            # Transcribe without touching disk
            ogg = encode_ogg_opus(b"\x00\x00" * 320 * 5)
            before_files = list(tmp_path.iterdir())
            t_resp = await stub.Transcribe(
                voice_pb2.TranscribeRequest(audio=ogg, mime_type="audio/ogg")
            )
            assert t_resp.text == "привет дук"
            assert t_resp.duration_ms > 0
            assert list(tmp_path.iterdir()) == before_files

            # Synthesize streams clause chunks in order with seq starting at 1 and eof=True
            chunks: list[voice_pb2.SynthesizeChunk] = []
            async for chunk in stub.Synthesize(
                voice_pb2.SynthesizeRequest(text="Первая фраза. Вторая фраза.", format="ogg_opus")
            ):
                chunks.append(chunk)
            assert len(chunks) >= 2
            assert [c.seq for c in chunks] == list(range(1, len(chunks) + 1))
            assert chunks[-1].eof is True
            assembled = b"".join(c.audio for c in chunks)
            assert assembled.startswith(b"OggS")
            assert assembled.count(b"OpusHead") == 1

            # Converse on connected Stream for node "phone"
            up_queue: asyncio.Queue[voice_pb2.AudioUp | None] = asyncio.Queue()
            await up_queue.put(voice_pb2.AudioUp(node="phone", epoch=1, seq=0))

            async def up_iter():
                while True:
                    item = await up_queue.get()
                    if item is None:
                        break
                    yield item

            call = stub.Stream(up_iter())
            received_down: list[voice_pb2.AudioDown] = []
            connected_event = asyncio.Event()

            async def read_down() -> None:
                saw_opus = False
                async for msg in call:
                    received_down.append(msg)
                    if msg.control == voice_pb2.CONTROL_RING:
                        await up_queue.put(
                            voice_pb2.AudioUp(node="phone", epoch=msg.epoch, call_accepted=True)
                        )
                    if msg.opus_frame:
                        saw_opus = True
                    if saw_opus and msg.control == voice_pb2.CONTROL_START_MIC:
                        connected_event.set()
                        break

            reader = asyncio.create_task(read_down())
            await hub.wait_for_node("phone", timeout=2.0)

            c_resp = await stub.Converse(
                voice_pb2.ConverseRequest(node="phone", prompt="Пора выходить.")
            )
            assert c_resp.started is True
            assert c_resp.node == "phone"

            await asyncio.wait_for(connected_event.wait(), timeout=2.0)
            await up_queue.put(None)
            await reader

            assert any(m.control == voice_pb2.CONTROL_RING for m in received_down)
            assert any(m.opus_frame for m in received_down)
            assert received_down[-1].control == voice_pb2.CONTROL_START_MIC
    finally:
        await server.stop(grace=0)


async def test_stream_hub_arbitrates_multi_node_wake() -> None:
    hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(frames_per_call=1),
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: FakeTurnDetector(),
        arbitration_ms=30,
    )
    kitchen = hub.register("kitchen")
    desk = hub.register("desk")

    await asyncio.gather(
        hub.handle_audio_up("kitchen", kitchen, voice_pb2.AudioUp(node="kitchen", wake_score=0.72)),
        hub.handle_audio_up("desk", desk, voice_pb2.AudioUp(node="desk", wake_score=0.91)),
    )

    assert kitchen.arbitration_lost is True
    assert desk.arbitration_lost is False
    assert kitchen.session.epoch == 2
    k_msg = kitchen.down_queue.get_nowait()
    assert k_msg is not None
    assert k_msg.control == voice_pb2.CONTROL_CLEAR
    assert k_msg.epoch == 2
    k_stop = kitchen.down_queue.get_nowait()
    assert k_stop is not None
    assert k_stop.control == voice_pb2.CONTROL_STOP_MIC
    assert k_stop.hud.phase == voice_pb2.HUD_PHASE_IDLE


async def test_brain_stream_full_roundtrip() -> None:
    rec = FakeRecognizer(default_text="привет")
    syn = FakeSynthesizer(frames_per_call=3)
    vad = FakeVad(speech_flags=[True, True] + [False] * 36)
    hub = StreamHub(
        recognizer=rec,
        synthesizer=syn,
        vad_factory=lambda: vad,
        turn_factory=lambda: FakeTurnDetector(complete=True),
    )

    server, port = await create_grpc_server(
        addr="127.0.0.1:0",
        recognizer=rec,
        synthesizer=syn,
        hub=hub,
    )
    await server.start()
    try:
        async with grpc.aio.insecure_channel(
            f"127.0.0.1:{port}",
            options=[("grpc.enable_http_proxy", 0)],
        ) as channel:
            stub = voice_pb2_grpc.VoiceServiceStub(channel)

            up_q: asyncio.Queue[voice_pb2.AudioUp | None] = asyncio.Queue()
            cmd_q: asyncio.Queue[voice_pb2.BrainCommand | None] = asyncio.Queue()

            async def q_iter(q):
                while True:
                    item = await q.get()
                    if item is None:
                        break
                    yield item

            stream_call = stub.Stream(q_iter(up_q))
            brain_call = stub.Brain(q_iter(cmd_q))

            await up_q.put(voice_pb2.AudioUp(node="desk", epoch=1, seq=0))
            await hub.wait_for_node("desk", timeout=2.0)

            down_frames: list[voice_pb2.AudioDown] = []

            async def read_stream() -> None:
                async for msg in stream_call:
                    down_frames.append(msg)
                    if msg.opus_frame:
                        await up_q.put(
                            voice_pb2.AudioUp(node="desk", epoch=msg.epoch, ack_down_seq=msg.seq)
                        )

            stream_reader = asyncio.create_task(read_stream())

            # Send 2 speech frames + 35 silence frames (700 ms) -> commits "привет" immediately
            frame = encode_opus_frame(b"\x01\x00" * 320)
            for seq in range(1, 38):
                await up_q.put(voice_pb2.AudioUp(node="desk", epoch=1, seq=seq, opus_frame=frame))

            ev1 = await asyncio.wait_for(brain_call.read(), timeout=2.0)
            assert ev1.turn_id == "desk-1"
            assert ev1.node == "desk"
            assert ev1.user_text == "привет"

            await cmd_q.put(
                voice_pb2.BrainCommand(turn_id=ev1.turn_id, node="desk", text="Привет! Чем помочь?")
            )
            ev2 = await asyncio.wait_for(brain_call.read(), timeout=2.0)
            assert ev2.turn_id == "desk-1"
            assert ev2.node == "desk"
            assert ev2.playback_finished is True
            assert ev2.interrupted is False
            assert ev2.played_text == "Привет! Чем помочь?"
            for _ in range(50):
                if any(m.opus_frame for m in down_frames):
                    break
                await asyncio.sleep(0.005)
            assert any(m.opus_frame for m in down_frames)

            await cmd_q.put(None)
            await up_q.put(None)
            await stream_reader
    finally:
        await server.stop(grace=0)


async def test_brain_stream_barge_in() -> None:
    rec = FakeRecognizer(default_text="стой")
    syn = FakeSynthesizer(frames_per_call=20)
    vad = FakeVad(default_speech=False)
    hub = StreamHub(
        recognizer=rec,
        synthesizer=syn,
        vad_factory=lambda: vad,
        turn_factory=lambda: FakeTurnDetector(complete=True),
        rtt_margin_ms=400,
    )

    server, port = await create_grpc_server(
        addr="127.0.0.1:0",
        recognizer=rec,
        synthesizer=syn,
        hub=hub,
    )
    await server.start()
    try:
        async with grpc.aio.insecure_channel(
            f"127.0.0.1:{port}",
            options=[("grpc.enable_http_proxy", 0)],
        ) as channel:
            stub = voice_pb2_grpc.VoiceServiceStub(channel)

            up_q: asyncio.Queue[voice_pb2.AudioUp | None] = asyncio.Queue()
            cmd_q: asyncio.Queue[voice_pb2.BrainCommand | None] = asyncio.Queue()

            async def q_iter(q):
                while True:
                    item = await q.get()
                    if item is None:
                        break
                    yield item

            stream_call = stub.Stream(q_iter(up_q))
            brain_call = stub.Brain(q_iter(cmd_q))

            await up_q.put(voice_pb2.AudioUp(node="desk", epoch=1, seq=0))
            await hub.wait_for_node("desk", timeout=2.0)

            down_frames: list[voice_pb2.AudioDown] = []
            got_10 = asyncio.Event()

            async def read_stream() -> None:
                async for msg in stream_call:
                    down_frames.append(msg)
                    if msg.opus_frame and msg.seq == 10:
                        got_10.set()

            stream_reader = asyncio.create_task(read_stream())

            await cmd_q.put(
                voice_pb2.BrainCommand(
                    turn_id="b1", node="desk", text="Первая фраза. Вторая фраза."
                )
            )
            await asyncio.wait_for(got_10.wait(), timeout=2.0)

            # Switch VAD to speech and send 18+ speech frames with ack_down_seq=10
            vad.default_speech = True
            speech_frame = encode_opus_frame(b"\x10\x00" * 320)
            for i in range(1, 20):
                await up_q.put(
                    voice_pb2.AudioUp(
                        node="desk",
                        epoch=1,
                        seq=i,
                        opus_frame=speech_frame,
                        ack_down_seq=10,
                    )
                )

            ev = await asyncio.wait_for(brain_call.read(), timeout=2.0)
            assert ev.turn_id == "b1"
            assert ev.node == "desk"
            assert ev.playback_finished is True
            assert ev.interrupted is True
            assert ev.played_text == "Первая фраза."

            controls = [
                m.control for m in down_frames if m.control != voice_pb2.CONTROL_UNSPECIFIED
            ]
            assert voice_pb2.CONTROL_HOLD not in controls
            assert voice_pb2.CONTROL_RESUME not in controls
            assert voice_pb2.CONTROL_CLEAR in controls
            assert hub._nodes["desk"].session.epoch == 2

            await cmd_q.put(None)
            await up_q.put(None)
            await stream_reader
    finally:
        await server.stop(grace=0)


async def test_stream_hub_serializes_converse_and_brain_playback() -> None:
    syn = FakeSynthesizer(frames_per_call=5)
    hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=syn,
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: FakeTurnDetector(),
    )
    conn = hub.register("desk")
    conn.in_call = True
    hub._bump_lease("desk", 60.0)

    hub.play_brain_command(
        voice_pb2.BrainCommand(turn_id="t1", node="desk", text="Первая длинная фраза.")
    )
    converse_task = asyncio.create_task(hub.start_converse("desk", "Вторая длинная фраза."))

    # Drain down_queue while feeding ack_down_seq so TCP pacing doesn't stall.
    down: list[voice_pb2.AudioDown] = []
    start_mic_seen = False
    while not start_mic_seen:
        msg = await asyncio.wait_for(conn.down_queue.get(), timeout=2.0)
        assert msg is not None
        down.append(msg)
        if msg.opus_frame:
            await hub.handle_audio_up(
                "desk",
                conn,
                voice_pb2.AudioUp(node="desk", epoch=msg.epoch, ack_down_seq=msg.seq),
            )
        if msg.control == voice_pb2.CONTROL_START_MIC:
            start_mic_seen = True

    assert await converse_task is True
    seqs = [m.seq for m in down if m.opus_frame]
    assert seqs == list(range(1, 11))
    assert down[-1].control == voice_pb2.CONTROL_START_MIC


async def test_brain_stream_reconnect_and_disconnected_node() -> None:
    rec = FakeRecognizer()
    syn = FakeSynthesizer(frames_per_call=2)
    hub = StreamHub(
        recognizer=rec,
        synthesizer=syn,
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: FakeTurnDetector(),
    )

    server, port = await create_grpc_server(
        addr="127.0.0.1:0",
        recognizer=rec,
        synthesizer=syn,
        hub=hub,
    )
    await server.start()
    try:
        async with grpc.aio.insecure_channel(
            f"127.0.0.1:{port}",
            options=[("grpc.enable_http_proxy", 0)],
        ) as channel:
            stub = voice_pb2_grpc.VoiceServiceStub(channel)

            cmd_q1: asyncio.Queue[voice_pb2.BrainCommand | None] = asyncio.Queue()
            cmd_q2: asyncio.Queue[voice_pb2.BrainCommand | None] = asyncio.Queue()

            async def q_iter(q):
                while True:
                    item = await q.get()
                    if item is None:
                        break
                    yield item

            brain1 = stub.Brain(q_iter(cmd_q1))
            await asyncio.sleep(0.05)

            # Second Brain client replaces the first cleanly
            brain2 = stub.Brain(q_iter(cmd_q2))
            eof1 = await asyncio.wait_for(brain1.read(), timeout=2.0)
            assert eof1 == grpc.aio.EOF

            # Disconnected node BrainCommand fails fast with interrupted=True
            await cmd_q2.put(
                voice_pb2.BrainCommand(turn_id="t-ghost", node="missing", text="Привет.")
            )
            ev = await asyncio.wait_for(brain2.read(), timeout=2.0)
            assert ev.turn_id == "t-ghost"
            assert ev.node == "missing"
            assert ev.playback_finished is True
            assert ev.interrupted is True
            assert ev.played_text == ""

            # stop_mic emits CONTROL_STOP_MIC without TTS or playback_finished
            desk = hub.register("desk")
            await cmd_q2.put(voice_pb2.BrainCommand(turn_id="t-silent", node="desk", stop_mic=True))
            down_msg = await asyncio.wait_for(desk.down_queue.get(), timeout=2.0)
            assert down_msg.control == voice_pb2.CONTROL_STOP_MIC
            assert syn.calls == []

            await cmd_q1.put(None)
            await cmd_q2.put(None)
    finally:
        await server.stop(grace=0)


async def test_stream_hub_defaults_barge_in_rms_and_unregister_cleanup() -> None:
    default_hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(),
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: FakeTurnDetector(),
    )
    assert default_hub._rtt_margin_ms == 1200
    assert default_hub._barge_in_min_rms == 0.0
    assert default_hub._speech_min_rms == 0.0
    assert default_hub._arbiter._arbitration_ms == 150

    hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(),
        vad_factory=lambda: FakeVad(default_speech=True),
        turn_factory=lambda: FakeTurnDetector(complete=False),
        barge_in_min_rms=850.0,
        speech_min_rms=320.0,
    )
    alpha = hub.register("alpha")
    beta = hub.register("beta")
    assert alpha.session._barge_in_min_rms == 850.0
    assert alpha.session._speech_min_rms == 320.0
    assert hub.last_active_node == "beta"
    assert await hub.wait_for_node("beta", timeout=0.05) is True

    loud_pcm = (
        (1500).to_bytes(2, "little", signed=True) * 16
        + (-1500).to_bytes(2, "little", signed=True) * 16
    ) * 10
    speech_frame = encode_opus_frame(loud_pcm)
    for seq in range(1, 6):
        await beta.session.on_audio_up(
            voice_pb2.AudioUp(node="beta", epoch=1, seq=seq, opus_frame=speech_frame)
        )
    assert beta.session._utt_active is True
    assert beta.session._utt_flush_task is not None

    dummy_play = asyncio.create_task(asyncio.sleep(10))
    hub._play_tasks["beta"] = dummy_play

    hub.unregister("beta")
    assert beta.session._utt_active is False
    assert beta.session._utt_flush_task is None
    await asyncio.sleep(0)
    assert dummy_play.cancelled() is True
    assert hub.last_active_node == "alpha"
    assert hub._node_events["beta"].is_set() is False

    hub.unregister("nonexistent")
    hub.unregister("alpha")
    assert hub.last_active_node is None


async def test_start_converse_skips_start_mic_when_interrupted() -> None:
    hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(frames_per_call=10),
        vad_factory=lambda: FakeVad(default_speech=False),
        turn_factory=lambda: FakeTurnDetector(),
    )
    conn = hub.register("desk")
    conn.in_call = True
    hub._bump_lease("desk", 60.0)
    converse_task = asyncio.create_task(hub.start_converse("desk", "Длинная фраза для прерывания."))
    for _ in range(50):
        if conn.session._playing:
            break
        await asyncio.sleep(0.002)
    assert conn.session._playing is True

    conn.session.cancel_playback()
    assert await converse_task is True

    down: list[voice_pb2.AudioDown] = []
    while not conn.down_queue.empty():
        msg = conn.down_queue.get_nowait()
        if msg is not None:
            down.append(msg)
    assert not any(m.control == voice_pb2.CONTROL_START_MIC for m in down)


async def test_pipeline_reconnecting_node_stream_is_not_evicted_by_stale_stream_cleanup() -> None:
    hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(frames_per_call=2),
        vad_factory=lambda: FakeVad(default_speech=False),
        turn_factory=lambda: FakeTurnDetector(),
    )
    old_conn = hub.register("laptop")
    new_conn = hub.register("laptop")

    # Displaced old_conn receives EOF sentinel immediately.
    assert old_conn.down_queue.get_nowait() is None

    # Stale cleanup from old stream must NOT evict new_conn or clear readiness event.
    hub.unregister("laptop", old_conn)
    assert await hub.wait_for_node("laptop", timeout=0.05) is True
    # Idle (!in_call) start_converse rings first instead of speaking uninvited:
    assert await hub.start_converse("laptop", "Проверка связи.", ring_timeout_s=0.02) is False
    ring_downs = _drain_down_queue(new_conn)
    assert any(m.control == voice_pb2.CONTROL_RING for m in ring_downs)
    assert not any(m.opus_frame for m in ring_downs)

    # Active call (in_call=True) start_converse speaks directly:
    new_conn.in_call = True
    hub._bump_lease("laptop", 60.0)
    assert await hub.start_converse("laptop", "Проверка связи.") is True
    assert not new_conn.down_queue.empty()

    # Actual cleanup of new_conn unregisters cleanly.
    hub.unregister("laptop", new_conn)
    assert await hub.start_converse("laptop", "Проверка связи.") is False


async def test_hang_up_aborts_playback_and_forwards_client_error() -> None:
    hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(frames_per_call=30),
        vad_factory=lambda: FakeVad(default_speech=False),
        turn_factory=lambda: FakeTurnDetector(),
    )
    brain_q = hub.attach_brain()
    conn = hub.register("phone")

    hub.play_brain_command(
        voice_pb2.BrainCommand(
            turn_id="t-long",
            node="phone",
            text="Очень длинный ответ, который пользователь сбрасывает кнопкой Hang up.",
        )
    )
    for _ in range(50):
        if conn.session._playing:
            break
        await asyncio.sleep(0.002)
    assert conn.session._playing is True

    await hub.handle_audio_up(
        "phone",
        conn,
        voice_pb2.AudioUp(
            node="phone",
            epoch=1,
            client_error="AudioRecord read failed (-3)",
            hang_up=True,
        ),
    )

    assert conn.session._playing is False
    assert conn.session.epoch == 2

    events: list[voice_pb2.BrainEvent] = []
    while not brain_q.empty():
        ev = brain_q.get_nowait()
        if ev is not None:
            events.append(ev)
    assert any(
        e.node == "phone" and e.client_error == "AudioRecord read failed (-3)" for e in events
    )
    assert any(e.node == "phone" and e.hang_up is True for e in events)

    downs: list[voice_pb2.AudioDown] = []
    while not conn.down_queue.empty():
        d = conn.down_queue.get_nowait()
        if d is not None:
            downs.append(d)
    assert any(
        d.control == voice_pb2.CONTROL_STOP_MIC
        and d.epoch == 2
        and d.hud.phase == voice_pb2.HUD_PHASE_IDLE
        for d in downs
    )


# Pipeline: End call plays farewell and stops mic only if uninterrupted
async def test_brain_end_call_plays_farewell_and_stops_mic_only_if_uninterrupted() -> None:
    rec = FakeRecognizer(default_text="подожди")
    syn = FakeSynthesizer(frames_per_call=10)
    vad = FakeVad(default_speech=False)
    hub = StreamHub(
        recognizer=rec,
        synthesizer=syn,
        vad_factory=lambda: vad,
        turn_factory=lambda: FakeTurnDetector(complete=True),
        rtt_margin_ms=400,
    )
    brain_q = hub.attach_brain()
    conn = hub.register("desk")
    conn.in_call = True

    # 1. Empty text with end_call=True behaves like stop_mic=True
    hub.play_brain_command(
        voice_pb2.BrainCommand(turn_id="end-empty", node="desk", text="", end_call=True)
    )
    empty_down = await asyncio.wait_for(conn.down_queue.get(), timeout=2.0)
    assert empty_down is not None
    assert empty_down.control == voice_pb2.CONTROL_STOP_MIC
    assert empty_down.hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert conn.in_call is False
    assert syn.calls == []

    # 2. Uninterrupted farewell plays text, emits playback_finished, then stops mic
    conn.in_call = True
    hub.play_brain_command(
        voice_pb2.BrainCommand(turn_id="end-ok", node="desk", text="До связи!", end_call=True)
    )
    downs_ok: list[voice_pb2.AudioDown] = []
    while True:
        msg = await asyncio.wait_for(conn.down_queue.get(), timeout=2.0)
        assert msg is not None
        downs_ok.append(msg)
        if msg.opus_frame:
            await hub.handle_audio_up(
                "desk",
                conn,
                voice_pb2.AudioUp(node="desk", epoch=msg.epoch, ack_down_seq=msg.seq),
            )
        if msg.control == voice_pb2.CONTROL_STOP_MIC:
            break

    ev_ok = await asyncio.wait_for(brain_q.get(), timeout=2.0)
    assert ev_ok is not None
    assert ev_ok.turn_id == "end-ok"
    assert ev_ok.playback_finished is True
    assert ev_ok.interrupted is False
    assert ev_ok.played_text == "До связи!"
    assert downs_ok[-1].control == voice_pb2.CONTROL_STOP_MIC
    assert downs_ok[-1].hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert conn.in_call is False

    # 3. Interrupted farewell does NOT send CONTROL_STOP_MIC
    conn.in_call = True
    base_seq = conn.session.sent_seq
    hub.play_brain_command(
        voice_pb2.BrainCommand(
            turn_id="end-barge",
            node="desk",
            text="Первая фраза. Вторая фраза.",
            end_call=True,
        )
    )
    while conn.session.sent_seq < base_seq + 5:
        msg = await asyncio.wait_for(conn.down_queue.get(), timeout=2.0)
        assert msg is not None

    vad.default_speech = True
    speech_frame = encode_opus_frame(b"\x10\x00" * 320)
    for i in range(1, 20):
        await hub.handle_audio_up(
            "desk",
            conn,
            voice_pb2.AudioUp(
                node="desk",
                epoch=conn.session.epoch,
                seq=i,
                opus_frame=speech_frame,
                ack_down_seq=base_seq + 2,
            ),
        )

    ev_barge = await asyncio.wait_for(brain_q.get(), timeout=2.0)
    assert ev_barge is not None
    assert ev_barge.turn_id == "end-barge"
    assert ev_barge.playback_finished is True
    assert ev_barge.interrupted is True
    assert ev_barge.played_text == "Первая фраза."

    remaining_downs: list[voice_pb2.AudioDown] = []
    while not conn.down_queue.empty():
        d = conn.down_queue.get_nowait()
        if d is not None:
            remaining_downs.append(d)
    assert not any(d.control == voice_pb2.CONTROL_STOP_MIC for d in remaining_downs)


# Pipeline: Outgoing voice_call returns declined or accepted from node UI
async def test_voice_service_call_lifecycle() -> None:
    rec = FakeRecognizer()
    syn = FakeSynthesizer(frames_per_call=2)
    hub = StreamHub(
        recognizer=rec,
        synthesizer=syn,
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: FakeTurnDetector(),
    )

    server, port = await create_grpc_server(
        addr="127.0.0.1:0",
        recognizer=rec,
        synthesizer=syn,
        hub=hub,
    )
    await server.start()
    try:
        async with grpc.aio.insecure_channel(
            f"127.0.0.1:{port}",
            options=[("grpc.enable_http_proxy", 0)],
        ) as channel:
            stub = voice_pb2_grpc.VoiceServiceStub(channel)

            # 1. Offline when no nodes connected
            off_resp = await stub.Call(
                voice_pb2.CallRequest(node="phone", prompt="Пора!", reason="Напоминание")
            )
            assert off_resp.outcome == voice_pb2.CALL_OUTCOME_OFFLINE
            assert off_resp.node == "phone"

            # 2. Explicit node ring: calling phone rings ONLY phone, leaving desk untouched
            phone = hub.register("phone")
            desk = hub.register("desk")
            call_task = stub.Call(
                voice_pb2.CallRequest(
                    node="phone",
                    prompt="Доброе утро!",
                    reason="Будильник",
                    timeout_ms=5000,
                )
            )
            phone_ring = await asyncio.wait_for(phone.down_queue.get(), timeout=2.0)
            assert phone_ring is not None and phone_ring.control == voice_pb2.CONTROL_RING
            assert phone_ring.hud.phase == voice_pb2.HUD_PHASE_RINGING
            assert phone_ring.hud.assistant_text == "Доброе утро!"
            assert phone_ring.hud.status_text == "Будильник"
            assert desk.down_queue.empty()

            await hub.handle_audio_up(
                "phone",
                phone,
                voice_pb2.AudioUp(node="phone", epoch=phone.session.epoch, call_accepted=True),
            )
            acc_resp = await asyncio.wait_for(call_task, timeout=2.0)
            assert acc_resp.outcome == voice_pb2.CALL_OUTCOME_ACCEPTED
            assert acc_resp.node == "phone"
            assert phone.in_call is True
            assert desk.down_queue.empty()

            phone_start = await asyncio.wait_for(phone.down_queue.get(), timeout=2.0)
            assert phone_start is not None
            assert phone_start.node == "phone"
            assert phone_start.epoch == phone.session.epoch
            assert phone_start.control == voice_pb2.CONTROL_START_MIC

            # 3. Calling an already-in-call node immediately speaks prompt
            in_call_resp = await stub.Call(
                voice_pb2.CallRequest(node="phone", prompt="Ещё одно сообщение.")
            )
            assert in_call_resp.outcome == voice_pb2.CALL_OUTCOME_ACCEPTED
            assert in_call_resp.node == "phone"
            for _ in range(50):
                if "Ещё одно сообщение." in syn.calls:
                    break
                await asyncio.sleep(0.01)
            assert "Ещё одно сообщение." in syn.calls

            # Drain phone queue and end call
            while not phone.down_queue.empty():
                phone.down_queue.get_nowait()
            phone.in_call = False

            # 4. Declined when target sends call_declined
            dec_task = stub.Call(
                voice_pb2.CallRequest(node="desk", prompt="Привет", timeout_ms=5000)
            )
            ring_msg = await asyncio.wait_for(desk.down_queue.get(), timeout=2.0)
            assert ring_msg is not None and ring_msg.control == voice_pb2.CONTROL_RING
            await hub.handle_audio_up(
                "desk",
                desk,
                voice_pb2.AudioUp(node="desk", epoch=desk.session.epoch, call_declined=True),
            )
            dec_resp = await asyncio.wait_for(dec_task, timeout=2.0)
            assert dec_resp.outcome == voice_pb2.CALL_OUTCOME_DECLINED
            assert dec_resp.node == "desk"
            dec_stop = await asyncio.wait_for(desk.down_queue.get(), timeout=2.0)
            assert dec_stop is not None
            assert dec_stop.control == voice_pb2.CONTROL_STOP_MIC
            assert dec_stop.hud.phase == voice_pb2.HUD_PHASE_IDLE

            # 5. No-answer timeout stops ringing and returns CALL_OUTCOME_NO_ANSWER
            no_ans_resp = await hub.call(
                node="desk", prompt="Никого нет?", reason="", timeout_s=0.05
            )
            assert no_ans_resp.outcome == voice_pb2.CALL_OUTCOME_NO_ANSWER
            assert no_ans_resp.node == "desk"
            ring_timeout_msg = await asyncio.wait_for(desk.down_queue.get(), timeout=2.0)
            stop_timeout_msg = await asyncio.wait_for(desk.down_queue.get(), timeout=2.0)
            assert (
                ring_timeout_msg is not None and ring_timeout_msg.control == voice_pb2.CONTROL_RING
            )
            assert (
                stop_timeout_msg is not None
                and stop_timeout_msg.control == voice_pb2.CONTROL_STOP_MIC
            )
            assert stop_timeout_msg.hud.phase == voice_pb2.HUD_PHASE_IDLE
    finally:
        await server.stop(grace=0)


async def test_explicit_node_call_and_empty_node_offline() -> None:
    hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(frames_per_call=2),
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: FakeTurnDetector(),
    )
    desk = hub.register("desk")
    phone = hub.register("phone")

    # Empty node returns CALL_OUTCOME_OFFLINE and does NOT ring any connected node
    empty_resp = await hub.call(node="", prompt="Доброе утро!", reason="", timeout_s=5.0)
    assert empty_resp.outcome == voice_pb2.CALL_OUTCOME_OFFLINE
    assert empty_resp.node == ""
    assert desk.down_queue.empty()
    assert phone.down_queue.empty()

    # Calling phone rings only phone with default status text
    call_task = asyncio.create_task(
        hub.call(node="phone", prompt="Доброе утро!", reason="", timeout_s=5.0)
    )
    phone_ring = await asyncio.wait_for(phone.down_queue.get(), timeout=2.0)
    assert phone_ring is not None and phone_ring.control == voice_pb2.CONTROL_RING
    assert phone_ring.node == "phone" and phone_ring.epoch == phone.session.epoch
    assert phone_ring.hud.status_text == "Incoming call from Duq"
    assert desk.down_queue.empty()

    await hub.handle_audio_up(
        "phone",
        phone,
        voice_pb2.AudioUp(node="phone", epoch=phone.session.epoch, call_declined=True),
    )

    resp = await asyncio.wait_for(call_task, timeout=1.0)
    assert resp.outcome == voice_pb2.CALL_OUTCOME_DECLINED
    assert resp.node == "phone"

    phone_stop = await asyncio.wait_for(phone.down_queue.get(), timeout=2.0)
    assert phone_stop is not None
    assert phone_stop.node == "phone" and phone_stop.epoch == phone.session.epoch
    assert phone_stop.control == voice_pb2.CONTROL_STOP_MIC
    assert phone_stop.hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert desk.down_queue.empty()
    assert "phone" not in hub._ring_waiters

    # Replacing an active ring waiter cancels the old waiter cleanly
    first_call = asyncio.create_task(
        hub.call(node="desk", prompt="Первый", reason="", timeout_s=5.0)
    )
    first_ring = await asyncio.wait_for(desk.down_queue.get(), timeout=1.0)
    assert first_ring is not None and first_ring.control == voice_pb2.CONTROL_RING
    old_waiter = hub._ring_waiters["desk"]

    second_call = asyncio.create_task(
        hub.call(node="desk", prompt="Второй", reason="", timeout_s=5.0)
    )
    second_ring = await asyncio.wait_for(desk.down_queue.get(), timeout=1.0)
    assert second_ring is not None and second_ring.control == voice_pb2.CONTROL_RING
    assert old_waiter.cancelled() is True

    await hub.handle_audio_up(
        "desk",
        desk,
        voice_pb2.AudioUp(node="desk", epoch=desk.session.epoch, call_declined=True),
    )
    second_resp = await asyncio.wait_for(second_call, timeout=1.0)
    assert second_resp.outcome == voice_pb2.CALL_OUTCOME_DECLINED
    try:
        await asyncio.wait_for(first_call, timeout=1.0)
    except asyncio.CancelledError:
        pass
    else:
        raise AssertionError("expected CancelledError")

    # External task cancellation cleans up _ring_waiters in finally
    while not desk.down_queue.empty():
        desk.down_queue.get_nowait()
    ext_cancel = asyncio.create_task(
        hub.call(node="desk", prompt="Отмена задачи", reason="", timeout_s=5.0)
    )
    await asyncio.wait_for(desk.down_queue.get(), timeout=1.0)
    waiter_to_cancel = hub._ring_waiters["desk"]
    ext_cancel.cancel()
    try:
        await ext_cancel
    except asyncio.CancelledError:
        pass
    else:
        raise AssertionError("expected CancelledError")
    assert "desk" not in hub._ring_waiters
    assert waiter_to_cancel.cancelled() is True


# Pipeline: Active session suppresses wake-word and manual call transfers floor
async def test_pipeline_active_session_suppresses_wake_word_and_manual_call_transfers_floor() -> (
    None
):
    rec = FakeRecognizer(default_text="привет от ноды")
    syn = FakeSynthesizer(frames_per_call=30)
    hub = StreamHub(
        recognizer=rec,
        synthesizer=syn,
        vad_factory=lambda: FakeVad(speech_flags=[True, True] + [False] * 36),
        turn_factory=lambda: FakeTurnDetector(complete=True),
        arbitration_ms=30,
    )
    brain_q = hub.attach_brain()
    phone = hub.register("phone")
    laptop = hub.register("laptop")

    speech_frame = encode_opus_frame(b"\x10\x00" * 320)

    # 1. Phone starts manual call (wake_score=0) and receives TTS playback
    await hub.handle_audio_up(
        "phone",
        phone,
        voice_pb2.AudioUp(node="phone", epoch=1, seq=1, opus_frame=speech_frame),
    )
    assert phone.in_call is True
    assert hub.last_active_node == "phone"

    hub.play_brain_command(
        voice_pb2.BrainCommand(
            turn_id="p1",
            node="phone",
            text="Первая фраза для телефона. Вторая длинная фраза для телефона.",
        )
    )
    for _ in range(50):
        if phone.session._playing:
            break
        await asyncio.sleep(0.002)
    assert phone.session._playing is True

    # 2. Laptop triggers wake-word (from phone's speaker) + trailing preroll frames
    await hub.handle_audio_up(
        "laptop",
        laptop,
        voice_pb2.AudioUp(node="laptop", epoch=1, seq=1, opus_frame=speech_frame, wake_score=0.85),
    )
    for seq in range(2, 16):
        await hub.handle_audio_up(
            "laptop",
            laptop,
            voice_pb2.AudioUp(node="laptop", epoch=1, seq=seq, opus_frame=speech_frame),
        )

    assert laptop.arbitration_lost is True
    assert laptop.in_call is False
    assert hub.last_active_node == "phone"
    assert phone.in_call is True

    laptop_downs: list[voice_pb2.AudioDown] = []
    while not laptop.down_queue.empty():
        d = laptop.down_queue.get_nowait()
        if d is not None:
            laptop_downs.append(d)
    assert [d.control for d in laptop_downs] == [
        voice_pb2.CONTROL_CLEAR,
        voice_pb2.CONTROL_STOP_MIC,
    ]
    assert laptop_downs[-1].hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert brain_q.empty() is True

    # 3. After drop window expires, explicit manual call on laptop (wake_score=0) preempts phone
    hub._drop_until["laptop"] = 0.0
    for seq in range(16, 54):
        await hub.handle_audio_up(
            "laptop",
            laptop,
            voice_pb2.AudioUp(
                node="laptop",
                epoch=laptop.session.epoch,
                seq=seq,
                opus_frame=speech_frame,
            ),
        )

    assert phone.in_call is False
    assert phone.session._playing is False
    assert laptop.in_call is True
    assert laptop.arbitration_lost is False
    assert hub.last_active_node == "laptop"

    phone_downs: list[voice_pb2.AudioDown] = []
    while not phone.down_queue.empty():
        d = phone.down_queue.get_nowait()
        if d is not None:
            phone_downs.append(d)
    assert any(d.control == voice_pb2.CONTROL_CLEAR for d in phone_downs)
    assert any(
        d.control == voice_pb2.CONTROL_STOP_MIC and d.hud.phase == voice_pb2.HUD_PHASE_IDLE
        for d in phone_downs
    )

    events: list[voice_pb2.BrainEvent] = []
    for _ in range(2):
        ev = await asyncio.wait_for(brain_q.get(), timeout=2.0)
        assert ev is not None
        events.append(ev)
    assert any(e.node == "phone" and e.hang_up is True for e in events)
    assert any(e.node == "laptop" and e.user_text == "привет от ноды" for e in events)

    # 4. Laptop hangs up -> phone wake-word now succeeds
    await hub.handle_audio_up(
        "laptop",
        laptop,
        voice_pb2.AudioUp(node="laptop", epoch=laptop.session.epoch, hang_up=True),
    )
    assert laptop.in_call is False
    await hub.handle_audio_up(
        "phone",
        phone,
        voice_pb2.AudioUp(
            node="phone",
            epoch=phone.session.epoch,
            seq=2,
            opus_frame=speech_frame,
            wake_score=0.82,
        ),
    )
    assert phone.arbitration_lost is False
    assert hub.last_active_node == "phone"

    # 5. Stale silent lease auto-expires so other node wake-word is not locked out
    phone.in_call = True
    hub._active_until["phone"] = 0.0
    await hub.handle_audio_up(
        "laptop",
        laptop,
        voice_pb2.AudioUp(
            node="laptop",
            epoch=laptop.session.epoch,
            seq=30,
            opus_frame=speech_frame,
            wake_score=0.88,
        ),
    )
    assert phone.in_call is False
    assert laptop.arbitration_lost is False
    assert hub.last_active_node == "laptop"

    # 6. Thinking status_text holds lease; stop_mic and unregister clear state
    hub.play_brain_command(
        voice_pb2.BrainCommand(turn_id="t-think", node="laptop", status_text="Working...")
    )
    assert hub._active_until["laptop"] > hub._now() + 20.0
    assert hub._other_live_node("phone", hub._now()) == "laptop"
    assert hub._other_live_node("laptop", hub._now()) is None

    phone.in_call = True
    hub._bump_lease("phone", 60.0)
    assert await hub.start_converse("phone", "Привет") is True
    assert phone.in_call is True
    assert "laptop" not in hub._active_until

    hub.play_brain_command(voice_pb2.BrainCommand(turn_id="t-stop", node="phone", stop_mic=True))
    assert "phone" not in hub._active_until
    assert hub._drop_until["phone"] > hub._now()

    hub._deactivate_node("laptop", laptop, now=hub._now(), notify_brain=True)
    hub.unregister("laptop")
    assert "laptop" not in hub._active_until
    assert "laptop" not in hub._drop_until


# Pipeline: Owner voiceprint rejects foreign speech and accepts enrolled owner speech
async def test_pipeline_owner_voiceprint_rejects_foreign_and_accepts_owner() -> None:
    import io
    import struct
    import wave

    import numpy as np
    import pytest

    class _FakeVoiceprintVerifier:
        def __init__(self, threshold: float = 0.5) -> None:
            self._threshold = threshold
            self._owner: np.ndarray | None = None

        def extract_embedding(self, pcm_s16le: bytes) -> list[float]:
            if len(pcm_s16le) < 16000:
                return []
            samples = np.frombuffer(pcm_s16le, dtype=np.int16)
            mean_val = float(np.mean(samples))
            vec = (
                np.array([1.0, 0.0], dtype=np.float32)
                if mean_val >= 0
                else np.array([0.0, 1.0], dtype=np.float32)
            )
            return [float(x) for x in vec]

        def set_owner_embedding(
            self, embedding: list[float], threshold: float | None = None
        ) -> tuple[bool, int]:
            if not embedding:
                self._owner = None
                return False, 0
            if len(embedding) != 2:
                raise ValueError("embedding dimension mismatch")
            vec = np.asarray(embedding, dtype=np.float32)
            norm = float(np.linalg.norm(vec))
            if norm <= 0:
                raise ValueError("zero norm")
            self._owner = vec / norm
            if threshold is not None and threshold > 0:
                self._threshold = threshold
            return True, len(embedding)

        def has_owner(self) -> bool:
            return self._owner is not None

        def verify(self, pcm_s16le: bytes) -> tuple[bool, float]:
            if self._owner is None:
                return True, 1.0
            probe = self.extract_embedding(pcm_s16le)
            if not probe:
                return True, 0.0
            score = float(np.dot(self._owner, np.asarray(probe, dtype=np.float32)))
            return score >= self._threshold, score

    # 1. Unconfigured verifier raises FAILED_PRECONDITION on both RPCs
    unconfigured_hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(),
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: FakeTurnDetector(),
    )
    unconf_srv, unconf_port = await create_grpc_server(
        addr="127.0.0.1:0",
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(),
        hub=unconfigured_hub,
    )
    await unconf_srv.start()
    try:
        async with grpc.aio.insecure_channel(
            f"127.0.0.1:{unconf_port}",
            options=[("grpc.enable_http_proxy", 0)],
        ) as ch:
            stub = voice_pb2_grpc.VoiceServiceStub(ch)
            with pytest.raises(grpc.aio.AioRpcError) as exc1:
                await stub.ExtractVoiceprint(
                    voice_pb2.ExtractVoiceprintRequest(
                        audio=b"\x01\x00" * 8000, mime_type="audio/pcm"
                    )
                )
            assert exc1.value.code() == grpc.StatusCode.FAILED_PRECONDITION
            with pytest.raises(grpc.aio.AioRpcError) as exc2:
                await stub.SetOwnerVoiceprint(
                    voice_pb2.SetOwnerVoiceprintRequest(embedding=[1.0, 0.0])
                )
            assert exc2.value.code() == grpc.StatusCode.FAILED_PRECONDITION
    finally:
        await unconf_srv.stop(grace=0)

    # 2. Configured verifier end-to-end pipeline
    rec = FakeRecognizer(default_text="привет")
    syn = FakeSynthesizer(frames_per_call=2)
    vad = FakeVad(speech_flags=[True] * 28 + [False] * 35 + [True] * 28 + [False] * 35)
    verifier = _FakeVoiceprintVerifier(threshold=0.5)
    hub = StreamHub(
        recognizer=rec,
        synthesizer=syn,
        vad_factory=lambda: vad,
        turn_factory=lambda: FakeTurnDetector(complete=True),
        speaker_verifier=verifier,
    )
    server, port = await create_grpc_server(
        addr="127.0.0.1:0",
        recognizer=rec,
        synthesizer=syn,
        hub=hub,
    )
    await server.start()
    try:
        async with grpc.aio.insecure_channel(
            f"127.0.0.1:{port}",
            options=[("grpc.enable_http_proxy", 0)],
        ) as channel:
            stub = voice_pb2_grpc.VoiceServiceStub(channel)

            # Extract from WAV and OGG and raw PCM
            owner_pcm = struct.pack("<9000h", *([4000] * 9000))  # 562.5 ms >= 0.55s
            wav_buf = io.BytesIO()
            with wave.open(wav_buf, "wb") as wf:
                wf.setnchannels(1)
                wf.setsampwidth(2)
                wf.setframerate(16000)
                wf.writeframes(owner_pcm)
            wav_resp = await stub.ExtractVoiceprint(
                voice_pb2.ExtractVoiceprintRequest(audio=wav_buf.getvalue(), mime_type="audio/wav")
            )
            assert list(wav_resp.embedding) == [1.0, 0.0]
            assert wav_resp.duration_ms == 562

            ogg_resp = await stub.ExtractVoiceprint(
                voice_pb2.ExtractVoiceprintRequest(
                    audio=encode_ogg_opus(owner_pcm), mime_type="audio/ogg"
                )
            )
            assert len(ogg_resp.embedding) == 2
            assert ogg_resp.duration_ms >= 560

            # Too short audio -> INVALID_ARGUMENT
            with pytest.raises(grpc.aio.AioRpcError) as exc_short:
                await stub.ExtractVoiceprint(
                    voice_pb2.ExtractVoiceprintRequest(
                        audio=b"\x01\x00" * 100, mime_type="audio/pcm"
                    )
                )
            assert exc_short.value.code() == grpc.StatusCode.INVALID_ARGUMENT

            # Invalid owner embedding -> INVALID_ARGUMENT
            with pytest.raises(grpc.aio.AioRpcError) as exc_dim:
                await stub.SetOwnerVoiceprint(
                    voice_pb2.SetOwnerVoiceprintRequest(embedding=[1.0, 0.0, 0.0])
                )
            assert exc_dim.value.code() == grpc.StatusCode.INVALID_ARGUMENT

            # Enroll owner voiceprint
            set_resp = await stub.SetOwnerVoiceprint(
                voice_pb2.SetOwnerVoiceprintRequest(
                    embedding=list(wav_resp.embedding), threshold=0.6
                )
            )
            assert set_resp.active is True
            assert set_resp.dim == 2

            # Stream + Brain: foreign speech rejected, owner speech accepted
            up_q: asyncio.Queue[voice_pb2.AudioUp | None] = asyncio.Queue()
            cmd_q: asyncio.Queue[voice_pb2.BrainCommand | None] = asyncio.Queue()

            async def q_iter(q):
                while True:
                    item = await q.get()
                    if item is None:
                        break
                    yield item

            stream_call = stub.Stream(q_iter(up_q))
            brain_call = stub.Brain(q_iter(cmd_q))

            await up_q.put(voice_pb2.AudioUp(node="desk", epoch=1, seq=0))
            await hub.wait_for_node("desk", timeout=2.0)

            foreign_frame = encode_opus_frame(struct.pack("<320h", *([-4000] * 320)))
            owner_frame = encode_opus_frame(struct.pack("<320h", *([4000] * 320)))

            # Foreign utterance: 28 speech frames (560 ms) + 35 silence frames (700 ms) -> rejected
            for seq in range(1, 64):
                await up_q.put(
                    voice_pb2.AudioUp(node="desk", epoch=1, seq=seq, opus_frame=foreign_frame)
                )

            # Owner utterance: 28 speech frames (560 ms) + 35 silence frames (700 ms) -> accepted
            for seq in range(64, 127):
                await up_q.put(
                    voice_pb2.AudioUp(node="desk", epoch=1, seq=seq, opus_frame=owner_frame)
                )

            ev = await asyncio.wait_for(brain_call.read(), timeout=3.0)
            assert ev.node == "desk"
            assert ev.user_text == "привет"
            assert len(rec.calls) == 1  # Foreign utterance never reached STT

            # ExtractVoiceprint with empty audio falls back to last utterance of node="desk"
            last_resp = await stub.ExtractVoiceprint(
                voice_pb2.ExtractVoiceprintRequest(node="desk")
            )
            assert list(last_resp.embedding) == [1.0, 0.0]
            assert last_resp.duration_ms >= 550

            # Clear owner voiceprint
            clear_resp = await stub.SetOwnerVoiceprint(voice_pb2.SetOwnerVoiceprintRequest())
            assert clear_resp.active is False
            assert clear_resp.dim == 0

            await cmd_q.put(None)
            await up_q.put(None)
            async for _ in stream_call:
                pass
            assert "desk" not in hub._last_utterance_pcm
            assert "desk" not in hub._last_utterance_ts
    finally:
        await server.stop(grace=0)


async def test_transcribe_caches_pcm_for_voiceprint_extraction() -> None:
    import struct

    import numpy as np

    class _FakeVerifier:
        def extract_embedding(self, pcm_s16le: bytes) -> list[float]:
            if len(pcm_s16le) < 16000:
                return []
            samples = np.frombuffer(pcm_s16le, dtype=np.int16)
            return [1.0, 0.0] if float(np.mean(samples)) >= 0 else [0.0, 1.0]

        def set_owner_embedding(
            self, embedding: list[float], threshold: float | None = None
        ) -> tuple[bool, int]:
            return bool(embedding), len(embedding)

        def has_owner(self) -> bool:
            return False

        def verify(self, pcm_s16le: bytes) -> tuple[bool, float]:
            return True, 1.0

    rec = FakeRecognizer(default_text="тест")
    syn = FakeSynthesizer(frames_per_call=1)
    hub = StreamHub(
        recognizer=rec,
        synthesizer=syn,
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: FakeTurnDetector(complete=True),
        speaker_verifier=_FakeVerifier(),
    )
    server, port = await create_grpc_server(
        addr="127.0.0.1:0",
        recognizer=rec,
        synthesizer=syn,
        hub=hub,
    )
    await server.start()
    try:
        async with grpc.aio.insecure_channel(
            f"127.0.0.1:{port}",
            options=[("grpc.enable_http_proxy", 0)],
        ) as channel:
            stub = voice_pb2_grpc.VoiceServiceStub(channel)

            neg_pcm = struct.pack("<9000h", *([-4000] * 9000))
            ogg = encode_ogg_opus(neg_pcm)
            t_resp = await stub.Transcribe(
                voice_pb2.TranscribeRequest(audio=ogg, mime_type="audio/ogg")
            )
            assert t_resp.text == "тест"

            vp_tg = await stub.ExtractVoiceprint(
                voice_pb2.ExtractVoiceprintRequest(audio=b"", node="")
            )
            assert list(vp_tg.embedding) == [0.0, 1.0]
            assert vp_tg.duration_ms >= 550

            await asyncio.sleep(0.01)
            pos_pcm = struct.pack("<9000h", *([4000] * 9000))
            hub.register("desk")
            hub._record_utterance_pcm("desk", pos_pcm)

            vp_node = await stub.ExtractVoiceprint(
                voice_pb2.ExtractVoiceprintRequest(audio=b"", node="")
            )
            assert list(vp_node.embedding) == [1.0, 0.0]

            hub.unregister("desk")
            assert "desk" not in hub._last_utterance_ts
    finally:
        await server.stop(grace=0)


def _drain_down_queue(conn: object) -> list[voice_pb2.AudioDown]:
    out: list[voice_pb2.AudioDown] = []
    q = conn.down_queue  # type: ignore[attr-defined]
    while not q.empty():
        item = q.get_nowait()
        if item is not None:
            out.append(item)
    return out


class _StubSpeakerVerifier:
    def __init__(self, *, matched: bool = False) -> None:
        self.matched = matched

    def extract_embedding(self, pcm_s16le: bytes) -> list[float]:
        return [1.0, 0.0]

    def set_owner_embedding(
        self, embedding: list[float], threshold: float | None = None
    ) -> tuple[bool, int]:
        return bool(embedding), len(embedding)

    def has_owner(self) -> bool:
        return True

    def verify(self, pcm_s16le: bytes) -> tuple[bool, float]:
        return self.matched, 0.9 if self.matched else 0.1


async def test_false_wake_speaker_mismatch_deactivates_node_immediately() -> None:
    hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(frames_per_call=1),
        vad_factory=lambda: FakeVad(default_speech=False),
        turn_factory=lambda: FakeTurnDetector(),
        speaker_verifier=_StubSpeakerVerifier(matched=False),
    )
    brain_q = hub.attach_brain()
    conn = hub.register("desk")
    # Even if a previous session had in_call=True, a new wake trigger must reset it.
    conn.in_call = True

    await hub.handle_audio_up(
        "desk",
        conn,
        voice_pb2.AudioUp(node="desk", epoch=1, seq=1, wake_score=0.9),
    )
    assert conn.in_call is False
    assert "desk" in hub._active_until
    _drain_down_queue(conn)

    conn.session._utt_active = True
    conn.session._utt_pcm = bytearray(b"\x10\x00" * 9000)
    await conn.session._finalize_utterance()

    assert conn.in_call is False
    assert "desk" not in hub._active_until
    down = _drain_down_queue(conn)
    assert [m.control for m in down] == [
        voice_pb2.CONTROL_CLEAR,
        voice_pb2.CONTROL_STOP_MIC,
    ]
    assert down[-1].hud.phase == voice_pb2.HUD_PHASE_IDLE
    assert down[-1].hud.status_text == ""
    while not brain_q.empty():
        ev = brain_q.get_nowait()
        assert ev is None or not ev.hang_up

    # Short (< 0.5 s = 8960 B) background "Okay." blip on unconfirmed wake MUST NOT bypass
    # speaker verification and auto-confirm a 5-minute call!
    hub._drop_until.pop("desk", None)
    await hub.handle_audio_up(
        "desk",
        conn,
        voice_pb2.AudioUp(node="desk", epoch=conn.session.epoch, seq=10, wake_score=0.9),
    )
    assert conn.in_call is False
    _drain_down_queue(conn)
    conn.session._utt_active = True
    conn.session._utt_pcm = bytearray(b"\x10\x00" * 4480)  # 8960 B < 12800 B
    await conn.session._finalize_utterance()
    assert conn.in_call is False
    assert "desk" not in hub._active_until
    short_down = _drain_down_queue(conn)
    assert [m.control for m in short_down] == [
        voice_pb2.CONTROL_CLEAR,
        voice_pb2.CONTROL_STOP_MIC,
    ]
    assert brain_q.empty() is True


async def test_manual_call_speaker_mismatch_keeps_mic_open() -> None:
    hub = StreamHub(
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(frames_per_call=1),
        vad_factory=lambda: FakeVad(default_speech=False),
        turn_factory=lambda: FakeTurnDetector(),
        speaker_verifier=_StubSpeakerVerifier(matched=False),
    )
    conn = hub.register("desk")
    opus_frame = encode_opus_frame(b"\x00\x00" * 320)

    await hub.handle_audio_up(
        "desk",
        conn,
        voice_pb2.AudioUp(node="desk", epoch=1, seq=1, opus_frame=opus_frame),
    )
    assert conn.in_call is True
    assert "desk" in hub._active_until
    _drain_down_queue(conn)

    conn.session._utt_active = True
    conn.session._utt_pcm = bytearray(b"\x10\x00" * 9000)
    await conn.session._finalize_utterance()

    assert conn.in_call is True
    assert "desk" in hub._active_until
    down = _drain_down_queue(conn)
    assert not any(m.control in (voice_pb2.CONTROL_CLEAR, voice_pb2.CONTROL_STOP_MIC) for m in down)
    assert any(
        m.hud.phase == voice_pb2.HUD_PHASE_IDLE
        and m.hud.status_text == "Voice filtered (speaker mismatch)"
        for m in down
    )


async def test_wake_session_confirmed_utterance_survives_subsequent_speaker_mismatch() -> None:
    verifier = _StubSpeakerVerifier(matched=True)
    hub = StreamHub(
        recognizer=FakeRecognizer(default_text="привет"),
        synthesizer=FakeSynthesizer(frames_per_call=1),
        vad_factory=lambda: FakeVad(default_speech=False),
        turn_factory=lambda: FakeTurnDetector(),
        speaker_verifier=verifier,
    )
    brain_q = hub.attach_brain()
    conn = hub.register("desk")

    await hub.handle_audio_up(
        "desk",
        conn,
        voice_pb2.AudioUp(node="desk", epoch=1, seq=1, wake_score=0.9),
    )
    assert conn.in_call is False

    # First utterance matches owner -> sets conn.in_call = True.
    conn.session._utt_active = True
    conn.session._utt_pcm = bytearray(b"\x10\x00" * 9000)
    await conn.session._finalize_utterance()
    await asyncio.sleep(0)
    assert conn.in_call is True
    ev = brain_q.get_nowait()
    assert ev is not None and ev.user_text == "привет"
    _drain_down_queue(conn)

    # Subsequent background mismatch while thinking is ignored without dropping call or HUD;
    # once thinking ends, mismatch emits "Voice filtered (speaker mismatch)" without dropping call.
    verifier.matched = False
    conn.session._utt_active = True
    conn.session._utt_pcm = bytearray(b"\x10\x00" * 9000)
    await conn.session._finalize_utterance()
    assert _drain_down_queue(conn) == []

    conn.session.clear_thinking()
    conn.session._utt_active = True
    conn.session._utt_pcm = bytearray(b"\x10\x00" * 9000)
    await conn.session._finalize_utterance()

    assert conn.in_call is True
    assert "desk" in hub._active_until
    down = _drain_down_queue(conn)
    assert not any(m.control in (voice_pb2.CONTROL_CLEAR, voice_pb2.CONTROL_STOP_MIC) for m in down)
    assert any(
        m.hud.phase == voice_pb2.HUD_PHASE_IDLE
        and m.hud.status_text == "Voice filtered (speaker mismatch)"
        for m in down
    )

    # Fallback & dedicated verify_barge_in dispatch on StreamHub._verify_barge_utterance:
    assert hub._verify_barge_utterance(b"\x10\x00" * 8000) == (False, 0.1)

    class _BargeCapableVerifier(_StubSpeakerVerifier):
        owner_set: bool = True

        def has_owner(self) -> bool:
            return self.owner_set

        def verify_barge_in(self, pcm_s16le: bytes) -> tuple[bool, float]:
            return True, 0.18

    barge_hub = StreamHub(
        recognizer=FakeRecognizer(default_text="привет"),
        synthesizer=FakeSynthesizer(frames_per_call=1),
        vad_factory=lambda: FakeVad(default_speech=False),
        turn_factory=lambda: FakeTurnDetector(),
        speaker_verifier=_BargeCapableVerifier(matched=False),
    )
    assert barge_hub._verify_utterance(b"\x10\x00" * 8000) == (False, 0.1)
    assert barge_hub._verify_barge_utterance(b"\x10\x00" * 8000) == (True, 0.18)
    no_owner_verifier = _BargeCapableVerifier(matched=False)
    no_owner_verifier.owner_set = False
    barge_hub._speaker_verifier = no_owner_verifier
    assert barge_hub._verify_barge_utterance(b"\x10\x00" * 8000) == (True, 1.0)
