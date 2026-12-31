from __future__ import annotations

import asyncio
import json
import logging
import time
from typing import Any

import numpy as np
import pytest

from duq_voice.gen.duq.voice.v1 import voice_pb2
from duq_voice.grpc_server import StreamHub
from duq_voice.session import BareVoiceSession
from duq_voice.speech import SmartTurnDetector, encode_opus_frame
from duq_voice.telemetry import (
    elapsed_ms,
    format_attributes,
    make_telemetry_event,
    new_traceparent,
    resolve_traceparent,
    unix_ms_now,
    valid_traceparent,
)
from tests.conftest import FakeClock, FakeRecognizer, FakeSynthesizer, FakeTurnDetector, FakeVad


def _parse_logs(caplog: pytest.LogCaptureFixture) -> list[dict[str, Any]]:
    records: list[dict[str, Any]] = []
    for rec in caplog.records:
        if rec.name == "duq_voice":
            try:
                data = json.loads(rec.getMessage())
            except json.JSONDecodeError:
                continue
            if isinstance(data, dict):
                records.append(data)
    return records


def _pcm_frame(amp: int = 2000) -> bytes:
    return encode_opus_frame(np.full(320, amp, dtype=np.int16).tobytes())


class _MonotonicSeq:
    """Deterministic monotonic_ns counter advancing by step_ms on each call."""

    def __init__(self, values_ms: list[int]) -> None:
        self._values_ns = [v * 1_000_000 for v in values_ms]
        self._idx = 0

    def __call__(self) -> int:
        val = self._values_ns[min(self._idx, len(self._values_ns) - 1)]
        self._idx += 1
        return val


class _ProbTurnDetector:
    def __init__(self, complete: bool, prob: float | bool | None) -> None:
        self.complete = complete
        self.last_prob = prob

    def is_complete(self, pcm: bytes) -> bool:
        return self.complete


class _EmptySynthesizer:
    def synthesize_pcm(self, text: str) -> bytes:
        return b""


class _RaisingRecognizer:
    def transcribe_pcm(self, pcm: bytes) -> str:
        raise RuntimeError("stt boom")


def test_traceparent_helpers_and_attributes(monkeypatch: pytest.MonkeyPatch) -> None:
    now_ms = unix_ms_now()
    assert abs(now_ms - int(time.time() * 1000)) < 5000

    monkeypatch.setattr(time, "monotonic_ns", _MonotonicSeq([100, 137, 200, 150]))
    start = time.monotonic_ns()
    assert elapsed_ms(start) == 37
    assert elapsed_ms(time.monotonic_ns()) == 0

    tp1 = new_traceparent()
    tp2 = new_traceparent()
    assert valid_traceparent(tp1)
    assert valid_traceparent(tp2)
    assert tp1 != tp2
    assert tp1.startswith("00-") and tp1.endswith("-01")
    assert len(tp1) == 55

    # Direct whitespace stripping test on valid_traceparent.
    valid_ws = "  00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01\t\n"
    assert valid_traceparent(valid_ws) is True
    assert not valid_traceparent("")
    assert not valid_traceparent("01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
    assert not valid_traceparent("00-4BF92F3577B34DA6A3CE929D0E0E4736-00F067AA0BA902B7-01")
    assert not valid_traceparent("00-00000000000000000000000000000000-00f067aa0ba902b7-01")
    assert not valid_traceparent("00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01")
    assert not valid_traceparent("00-abcd-ef01-01")

    assert resolve_traceparent(valid_ws) == valid_ws.strip()
    assert valid_traceparent(resolve_traceparent(""))
    assert valid_traceparent(resolve_traceparent("invalid"))

    attrs = format_attributes(
        {
            "matched": True,
            "complete": False,
            "score": 0.812,
            "pcm_bytes": 16000,
            "pcm": "raw-pcm-string",
            "raw_bytes": bytearray(b"abc"),
            "mem": memoryview(b"xyz"),
            "Audio": "AAAA",
            "img_base64": "BBBB",
            "opus_frame": "CCCC",
            "pcm_b64": "DDDD",
            "authorization": "Bearer secret",
            "bearer": "xyz",
            "API_TOKEN": "tok",
            "api_key": "key123",
            "client_secret": "sec",
            "password": "pw",
            "cookie": "sid=1",
            "empty": None,
            "long": "x" * 400,
        }
    )
    assert attrs == {
        "matched": "true",
        "complete": "false",
        "score": "0.812",
        "pcm_bytes": "16000",
        "long": "x" * 256,
    }

    ev = make_telemetry_event("stt_ms", duration_ms=-5, ok=True, unix_ms=12345, chars=7)
    assert ev.name == "stt_ms"
    assert ev.duration_ms == 0
    assert ev.ok is True
    assert ev.unix_ms == 12345
    assert dict(ev.attributes) == {"chars": "7"}

    ev_default_ts = make_telemetry_event("utterance_started", duration_ms=12, ok=False)
    assert ev_default_ts.duration_ms == 12
    assert ev_default_ts.ok is False
    assert abs(ev_default_ts.unix_ms - unix_ms_now()) < 5000


def test_smart_turn_detector_exposes_last_prob() -> None:
    class _StubSession:
        def __init__(self, prob: float) -> None:
            self._prob = prob

        def run(self, _out: Any, _inp: dict[str, Any]) -> list[np.ndarray]:
            return [np.array([[self._prob]], dtype=np.float32)]

    det = object.__new__(SmartTurnDetector)
    det._input_name = "input"
    det._threshold = 0.65
    det._session = _StubSession(0.82)  # type: ignore[assignment]

    assert det.is_complete(b"") is False
    assert det.last_prob == 0.0

    pcm = np.full(1600, 1000, dtype=np.int16).tobytes()
    assert det.is_complete(pcm) is True
    assert det.last_prob is not None and abs(det.last_prob - 0.82) < 1e-6

    det._session = _StubSession(0.31)  # type: ignore[assignment]
    assert det.is_complete(pcm) is False
    assert det.last_prob is not None and abs(det.last_prob - 0.31) < 1e-6


async def test_session_utterance_stages_durations_fallbacks_and_no_leaks(
    caplog: pytest.LogCaptureFixture,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    clock = FakeClock()
    rec = FakeRecognizer(default_text="Привет мир")
    syn = FakeSynthesizer(frames_per_call=3)
    vad = FakeVad()
    turn = _ProbTurnDetector(complete=True, prob=0.91234)
    emitted: list[voice_pb2.TelemetryEvent] = []
    turn_snapshots: list[tuple[str, str, list[str]]] = []

    def fail_on_first_call(ev: voice_pb2.TelemetryEvent) -> None:
        emitted.append(ev)
        if len(emitted) == 1:
            raise RuntimeError("observer failed")

    async def on_turn(text: str, tp: str, events: list[voice_pb2.TelemetryEvent]) -> None:
        turn_snapshots.append((text, tp, [e.name for e in events]))

    # Exact durations: smart_turn=41 ms, speaker_verified=23 ms, stt_ms=67 ms.
    monkeypatch.setattr(time, "monotonic_ns", _MonotonicSeq([1000, 1041, 2000, 2023, 3000, 3067]))

    session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=vad,
        turn_detector=turn,
        verify_speaker=lambda pcm: (True, 0.87654),
        on_user_turn=on_turn,
        emit_telemetry=fail_on_first_call,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )

    frame = _pcm_frame()
    with caplog.at_level(logging.INFO, logger="duq_voice"):
        session._log_event("idle_probe", extra=1)
        for seq in range(1, 31):
            vad.speech_flags.append(True)
            await session.on_audio_up(
                voice_pb2.AudioUp(node="desk", epoch=1, seq=seq, opus_frame=frame)
            )
        for seq in range(31, 66):
            vad.speech_flags.append(False)
            await session.on_audio_up(
                voice_pb2.AudioUp(node="desk", epoch=1, seq=seq, opus_frame=frame)
            )
        tp_first = session.traceparent
        assert valid_traceparent(tp_first)
        # Immediately start a new utterance before the scheduled _run_turn executes:
        # snapshot captured in _finalize_utterance must stay isolated.
        vad.speech_flags.append(True)
        await session.on_audio_up(voice_pb2.AudioUp(node="desk", epoch=1, seq=66, opus_frame=frame))
        tp_second = session.traceparent
        assert valid_traceparent(tp_second) and tp_second != tp_first
        await asyncio.sleep(0)

    assert turn_snapshots == [
        ("Привет мир", tp_first, ["utterance_started", "smart_turn", "speaker_verified", "stt_ms"])
    ]
    assert [e.name for e in session.drain_telemetry_events()] == ["utterance_started"]

    logs = _parse_logs(caplog)
    idle_log = next(item for item in logs if item["event"] == "idle_probe")
    assert idle_log["node"] == "desk"
    assert isinstance(idle_log["unix_ms"], int) and idle_log["unix_ms"] > 0
    assert idle_log["extra"] == 1
    assert "turn_id" not in idle_log
    assert "traceparent" not in idle_log

    by_name = {ev.name: ev for ev in emitted}
    assert by_name["smart_turn"].duration_ms == 41
    assert by_name["smart_turn"].attributes["prob"] == "0.912"
    assert by_name["smart_turn"].attributes["complete"] == "true"
    assert by_name["speaker_verified"].duration_ms == 23
    assert by_name["speaker_verified"].ok is True
    assert by_name["speaker_verified"].attributes["matched"] == "true"
    assert by_name["speaker_verified"].attributes["score"] == "0.877"
    assert int(by_name["speaker_verified"].attributes["pcm_bytes"]) >= 16000
    assert by_name["stt_ms"].duration_ms == 67
    assert by_name["stt_ms"].ok is True
    assert by_name["stt_ms"].attributes["chars"] == str(len("Привет мир"))

    for ev_name in ("utterance_started", "smart_turn", "speaker_verified", "stt_ms"):
        stage_log = next(item for item in logs if item["event"] == ev_name)
        assert stage_log["traceparent"] == tp_first

    # smart_turn fallback when last_prob is None or bool (True must NOT be treated as 1.0 float).
    for raw_prob in (None, True):
        emitted.clear()
        fb_vad = FakeVad()
        fb_session = BareVoiceSession(
            node="desk",
            recognizer=FakeRecognizer(),
            synthesizer=syn,
            vad=fb_vad,
            turn_detector=_ProbTurnDetector(complete=False, prob=raw_prob),
            emit_telemetry=emitted.append,
            sleep_fn=clock.sleep,
            now_ms_fn=clock.now_ms,
        )
        fb_vad.speech_flags.append(True)
        await fb_session.on_audio_up(
            voice_pb2.AudioUp(node="desk", epoch=1, seq=1, opus_frame=frame)
        )
        for seq in range(2, 37):
            fb_vad.speech_flags.append(False)
            await fb_session.on_audio_up(
                voice_pb2.AudioUp(node="desk", epoch=1, seq=seq, opus_frame=frame)
            )
        st_ev = next(ev for ev in emitted if ev.name == "smart_turn")
        assert st_ev.attributes["prob"] == "0.0"
        assert st_ev.attributes["complete"] == "false"

    # Active turn_id appears in _log_event when bound; reset_utterance clears turn AND buffer.
    caplog.clear()
    with caplog.at_level(logging.INFO, logger="duq_voice"):
        bound_tp = session.bind_turn(
            "desk-9", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
        )
        session._emit_stage("utterance_started", duration_ms=0, ok=True, frame_rms=10.0)
        session._log_event("bound_probe")
    bound_log = next(item for item in _parse_logs(caplog) if item["event"] == "bound_probe")
    assert bound_log["turn_id"] == "desk-9"
    assert bound_log["traceparent"] == bound_tp
    session.reset_utterance()
    assert session.turn_id == ""
    assert session.traceparent == ""
    assert session.drain_telemetry_events() == []

    # Rejected speaker_verified clears pending telemetry and traceparent/turn_id.
    emitted.clear()
    mismatch_session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=FakeVad(),
        turn_detector=FakeTurnDetector(complete=True),
        verify_speaker=lambda pcm: (False, 0.1234),
        emit_telemetry=emitted.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )
    mismatch_session.bind_turn("old-turn", "")
    mismatch_session._utt_active = True
    mismatch_session._utt_pcm.extend(b"\x01\x00" * 9000)
    mismatch_session._utt_speech_bytes = len(mismatch_session._utt_pcm)
    await mismatch_session._finalize_utterance()
    spk_ev = next(ev for ev in emitted if ev.name == "speaker_verified")
    assert spk_ev.ok is True
    assert spk_ev.attributes["matched"] == "false"
    assert spk_ev.attributes["score"] == "0.123"
    assert mismatch_session.drain_telemetry_events() == []
    assert mismatch_session.turn_id == ""
    assert mismatch_session.traceparent == ""

    # Verifier exception records speaker_verified(ok=False, matched=false) and re-raises.
    emitted.clear()

    def _raising_verifier(_pcm: bytes) -> tuple[bool, float]:
        raise RuntimeError("verifier boom")

    verify_err_session = BareVoiceSession(
        node="desk",
        recognizer=rec,
        synthesizer=syn,
        vad=FakeVad(),
        turn_detector=FakeTurnDetector(complete=True),
        verify_speaker=_raising_verifier,
        emit_telemetry=emitted.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )
    verify_err_session._utt_active = True
    verify_err_session._utt_pcm.extend(b"\x01\x00" * 9000)
    verify_err_session._utt_speech_bytes = len(verify_err_session._utt_pcm)
    with pytest.raises(RuntimeError, match="verifier boom"):
        await verify_err_session._finalize_utterance()
    spk_err_ev = next(ev for ev in emitted if ev.name == "speaker_verified")
    assert spk_err_ev.ok is False
    assert spk_err_ev.attributes["matched"] == "false"
    assert spk_err_ev.attributes["score"] == "0.0"

    # Empty STT / breath filler clears pending telemetry and traceparent/turn_id.
    emitted.clear()
    empty_stt = BareVoiceSession(
        node="desk",
        recognizer=FakeRecognizer(default_text="hmm"),
        synthesizer=syn,
        vad=FakeVad(),
        turn_detector=FakeTurnDetector(complete=True),
        emit_telemetry=emitted.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )
    empty_stt.bind_turn("old-turn", "")
    empty_stt._utt_active = True
    empty_stt._utt_pcm.extend(b"\x01\x00" * 2000)
    empty_stt._utt_speech_bytes = len(empty_stt._utt_pcm)
    await empty_stt._finalize_utterance()
    assert any(
        ev.name == "stt_ms" and ev.ok is True and ev.attributes["chars"] == "0" for ev in emitted
    )
    assert empty_stt.drain_telemetry_events() == []
    assert empty_stt.turn_id == ""
    assert empty_stt.traceparent == ""

    # STT failure records stt_ms(ok=False, chars=0) and re-raises.
    emitted.clear()
    err_session = BareVoiceSession(
        node="desk",
        recognizer=_RaisingRecognizer(),
        synthesizer=syn,
        vad=FakeVad(),
        turn_detector=FakeTurnDetector(complete=True),
        emit_telemetry=emitted.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )
    err_session._utt_active = True
    err_session._utt_pcm.extend(b"\x01\x00" * 2000)
    err_session._utt_speech_bytes = len(err_session._utt_pcm)
    with pytest.raises(RuntimeError, match="stt boom"):
        await err_session._finalize_utterance()
    stt_err_ev = next(ev for ev in emitted if ev.name == "stt_ms")
    assert stt_err_ev.ok is False
    assert stt_err_ev.attributes["chars"] == "0"
    assert int(stt_err_ev.attributes["pcm_bytes"]) == 4000

    # Pending buffer is bounded at 64 events.
    for idx in range(70):
        session._emit_stage("utterance_started", duration_ms=idx, ok=True)
    capped = session.drain_telemetry_events()
    assert len(capped) == 64
    assert [e.duration_ms for e in capped[:2]] == [6, 7]


async def test_session_playback_barge_in_and_cancel_branches(
    caplog: pytest.LogCaptureFixture,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    clock = FakeClock()
    emitted: list[voice_pb2.TelemetryEvent] = []
    down: list[voice_pb2.AudioDown] = []
    barge_results = iter([(False, 0.2149), (True, 0.9456)])

    session = BareVoiceSession(
        node="desk",
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(frames_per_call=4),
        vad=FakeVad(),
        turn_detector=FakeTurnDetector(),
        verify_barge_speaker=lambda pcm: next(barge_results),
        emit_fn=down.append,
        emit_telemetry=emitted.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
        rtt_margin_ms=400,
    )

    # 1. Normal completion with exact TTFA (19 ms) and total duration (85 ms).
    monkeypatch.setattr(time, "monotonic_ns", _MonotonicSeq([500, 519, 585]))
    tp1 = session.bind_turn("desk-1", "")
    play_task = asyncio.create_task(session.play_text("Отлично, работаем дальше.", down.append))
    for _ in range(20):
        if play_task.done():
            break
        await clock.advance(25)
        await asyncio.sleep(0.001)
    await play_task
    assert [ev.name for ev in emitted] == ["tts_ttfa_ms", "playback_finished"]
    assert emitted[0].ok is True and emitted[0].duration_ms == 19
    assert emitted[1].ok is True and emitted[1].duration_ms == 85
    assert emitted[1].attributes["interrupted"] == "false"
    assert session.traceparent == tp1

    # 2. Empty synth output emits tts_ttfa_ms(ok=False) and playback_finished.
    emitted.clear()
    empty_session = BareVoiceSession(
        node="desk",
        recognizer=FakeRecognizer(),
        synthesizer=_EmptySynthesizer(),
        vad=FakeVad(),
        turn_detector=FakeTurnDetector(),
        emit_telemetry=emitted.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )
    await empty_session.play_text("Тишина в эфире.", down.append)
    assert [ev.name for ev in emitted] == ["tts_ttfa_ms", "playback_finished"]
    assert emitted[0].ok is False
    assert emitted[1].ok is True

    # 3. barge_in_speaker_verified(matched=False) does not commit; matched=True commits
    #    and rotates traceparent after playback exits.
    monkeypatch.setattr(
        time, "monotonic_ns", _MonotonicSeq([1000, 1011, 2000, 2033, 3000, 3044, 1090])
    )
    emitted.clear()
    session.drain_telemetry_events()
    tp2 = session.bind_turn("desk-2", "00-11111111111111111111111111111111-2222222222222222-01")
    play_task2 = asyncio.create_task(
        session.play_text("Первое длинное предложение. Второе длинное предложение.", down.append)
    )
    await asyncio.sleep(0.005)
    session._speech_pcm = bytearray(b"\x01\x00" * 7000)
    await session._evaluate_barge_in()
    assert not play_task2.done()
    await session._evaluate_barge_in()
    await play_task2
    assert [ev.name for ev in emitted] == [
        "tts_ttfa_ms",
        "barge_in_speaker_verified",
        "barge_in_speaker_verified",
        "barge_in_committed",
        "playback_interrupted",
    ]
    assert emitted[1].ok is True and emitted[1].duration_ms == 33
    assert emitted[1].attributes["matched"] == "false"
    assert emitted[1].attributes["score"] == "0.215"
    assert emitted[2].ok is True and emitted[2].duration_ms == 44
    assert emitted[2].attributes["matched"] == "true"
    assert emitted[2].attributes["score"] == "0.946"
    assert emitted[3].ok is True and emitted[3].attributes["turn_id"] == "desk-2"
    assert emitted[4].ok is False and emitted[4].attributes["interrupted"] == "true"
    assert valid_traceparent(session.traceparent) and session.traceparent != tp2
    assert session.turn_id == ""

    # 3b. Barge verifier exception records barge_in_speaker_verified(ok=False, matched=false).
    emitted.clear()

    def _raising_barge(_pcm: bytes) -> tuple[bool, float]:
        raise RuntimeError("barge boom")

    barge_err_session = BareVoiceSession(
        node="desk",
        recognizer=FakeRecognizer(),
        synthesizer=FakeSynthesizer(frames_per_call=4),
        vad=FakeVad(),
        turn_detector=FakeTurnDetector(),
        verify_barge_speaker=_raising_barge,
        emit_telemetry=emitted.append,
        sleep_fn=clock.sleep,
        now_ms_fn=clock.now_ms,
    )
    barge_err_session._speech_pcm = bytearray(b"\x01\x00" * 7000)
    with pytest.raises(RuntimeError, match="barge boom"):
        await barge_err_session._evaluate_barge_in()
    assert len(emitted) == 1
    assert emitted[0].name == "barge_in_speaker_verified"
    assert emitted[0].ok is False
    assert emitted[0].attributes["matched"] == "false"
    assert emitted[0].attributes["score"] == "0.0"

    # 4. barge_in_committed with empty turn_id omits turn_id from log and attributes.
    emitted.clear()
    caplog.clear()
    with caplog.at_level(logging.INFO, logger="duq_voice"):
        session._turn_id = ""
        await session._commit_barge_in()
    bc_ev = next(ev for ev in emitted if ev.name == "barge_in_committed")
    assert "turn_id" not in bc_ev.attributes
    bc_log = next(item for item in _parse_logs(caplog) if item["event"] == "barge_in_committed")
    assert "turn_id" not in bc_log

    # 5. Task cancellation BEFORE TTFA emits tts_ttfa_ms(ok=False) and playback_interrupted
    #    without buffering either event.
    monkeypatch.setattr(time, "monotonic_ns", _MonotonicSeq([4000, 4052]))
    emitted.clear()
    session.drain_telemetry_events()
    gate = asyncio.Event()

    async def blocked_synth(_clause: str) -> list[bytes]:
        await gate.wait()
        return []

    monkeypatch.setattr(session, "_synth_clause_frames", blocked_synth)
    cancel_before = asyncio.create_task(
        session.play_text("Первая фраза. Вторая фраза.", down.append)
    )
    await asyncio.sleep(0.001)
    cancel_before.cancel()
    with pytest.raises(asyncio.CancelledError):
        await cancel_before
    assert [(ev.name, ev.ok, ev.duration_ms) for ev in emitted] == [
        ("tts_ttfa_ms", False, 52),
        ("playback_interrupted", False, 52),
    ]
    assert session.drain_telemetry_events() == []

    # 6. Task cancellation AFTER TTFA removes buffered tts_ttfa_ms and does not buffer interruption.
    monkeypatch.undo()
    emitted.clear()
    session.drain_telemetry_events()
    session.bind_turn("desk-3", "")
    cancel_after = asyncio.create_task(
        session.play_text("Первая фраза. Вторая фраза.", down.append)
    )
    for _ in range(50):
        if any(ev.name == "tts_ttfa_ms" for ev in emitted):
            break
        await asyncio.sleep(0.001)
    cancel_after.cancel()
    with pytest.raises(asyncio.CancelledError):
        await cancel_after
    assert [(ev.name, ev.ok) for ev in emitted] == [
        ("tts_ttfa_ms", True),
        ("playback_interrupted", False),
    ]
    assert session.drain_telemetry_events() == []


async def test_stream_hub_propagation_cancel_isolation_and_converse_no_leak() -> None:
    emitted_cb: list[voice_pb2.TelemetryEvent] = []
    hub = StreamHub(
        recognizer=FakeRecognizer(default_text="привет от пользователя"),
        synthesizer=FakeSynthesizer(frames_per_call=4),
        vad_factory=lambda: FakeVad(),
        turn_factory=lambda: _ProbTurnDetector(complete=True, prob=0.88),
        emit_telemetry=emitted_cb.append,
    )
    brain_q = hub.attach_brain()
    conn = hub.register("desk")
    frame = _pcm_frame()

    # Utterance emits BrainEvent with valid traceparent and exact stage events.
    for seq in range(1, 5):
        conn.session._vad.speech_flags.append(True)  # type: ignore[attr-defined]
        await hub.handle_audio_up(
            "desk", conn, voice_pb2.AudioUp(node="desk", epoch=1, seq=seq, opus_frame=frame)
        )
    for seq in range(5, 40):
        conn.session._vad.speech_flags.append(False)  # type: ignore[attr-defined]
        await hub.handle_audio_up(
            "desk", conn, voice_pb2.AudioUp(node="desk", epoch=1, seq=seq, opus_frame=frame)
        )
    ev_user = await asyncio.wait_for(brain_q.get(), timeout=1.0)
    assert ev_user is not None
    assert ev_user.user_text == "привет от пользователя"
    assert valid_traceparent(ev_user.traceparent)
    user_ev_names = [e.name for e in ev_user.telemetry_events]
    assert user_ev_names == ["utterance_started", "smart_turn", "stt_ms"]
    assert all(e.unix_ms > 0 for e in ev_user.telemetry_events)
    assert [e.name for e in emitted_cb] == user_ev_names

    # BrainCommand preserves incoming traceparent and attaches playback events.
    incoming_tp = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
    hub.play_brain_command(
        voice_pb2.BrainCommand(
            turn_id=ev_user.turn_id,
            node="desk",
            text="Привет! Чем помочь?",
            traceparent=incoming_tp,
        )
    )
    ev_done = await asyncio.wait_for(brain_q.get(), timeout=1.0)
    assert ev_done is not None
    assert ev_done.playback_finished is True
    assert ev_done.interrupted is False
    assert ev_done.traceparent == incoming_tp
    assert [e.name for e in ev_done.telemetry_events] == ["tts_ttfa_ms", "playback_finished"]

    # Cancelling prev playback after buffered barge_in_speaker_verified must not leak into next cmd.
    hub.play_brain_command(
        voice_pb2.BrainCommand(
            turn_id="t-prev",
            node="desk",
            text="Первое длинное предложение. Второе длинное предложение.",
            traceparent=incoming_tp,
        )
    )
    await asyncio.sleep(0.005)
    conn.session._emit_stage(
        "barge_in_speaker_verified", duration_ms=10, ok=True, matched=False, score=0.1
    )
    next_tp = "00-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-bbbbbbbbbbbbbbbb-01"
    hub.play_brain_command(
        voice_pb2.BrainCommand(
            turn_id="t-next",
            node="desk",
            text="Короткий ответ.",
            traceparent=next_tp,
        )
    )
    ev_next = await asyncio.wait_for(brain_q.get(), timeout=1.0)
    assert ev_next is not None
    assert ev_next.turn_id == "t-next"
    assert ev_next.traceparent == next_tp
    assert [e.name for e in ev_next.telemetry_events] == ["tts_ttfa_ms", "playback_finished"]

    # Empty BrainCommand.text on a live node emits playback_finished(interrupted=False).
    hub.play_brain_command(
        voice_pb2.BrainCommand(turn_id="t-empty-live", node="desk", traceparent=incoming_tp)
    )
    ev_empty_live = await asyncio.wait_for(brain_q.get(), timeout=1.0)
    assert ev_empty_live is not None
    assert ev_empty_live.playback_finished is True
    assert ev_empty_live.interrupted is False
    assert ev_empty_live.traceparent == incoming_tp

    # BrainCommand with empty traceparent on offline node gets a valid generated traceparent.
    hub.play_brain_command(voice_pb2.BrainCommand(turn_id="t-off", node="offline", text="Привет."))
    ev_off = await asyncio.wait_for(brain_q.get(), timeout=1.0)
    assert ev_off is not None
    assert ev_off.playback_finished is True
    assert ev_off.interrupted is True
    assert valid_traceparent(ev_off.traceparent)

    # Proactive _converse_on_conn drains stale events before and drains TTS events after.
    conn.session._emit_stage("utterance_started", duration_ms=0, ok=True, frame_rms=55.0)
    await hub._converse_on_conn("desk", conn, "Проактивный звонок.")
    assert conn.session.drain_telemetry_events() == []

    # hang_up with empty buffer emits empty traceparent and no telemetry_events.
    await hub.handle_audio_up("desk", conn, voice_pb2.AudioUp(node="desk", hang_up=True))
    ev_hang_empty = await asyncio.wait_for(brain_q.get(), timeout=1.0)
    assert ev_hang_empty is not None
    assert ev_hang_empty.hang_up is True
    assert ev_hang_empty.traceparent == ""
    assert list(ev_hang_empty.telemetry_events) == []

    # _deactivate_node(notify_brain=True) flushes pending events and preserves traceparent.
    conn.in_call = True
    hub._active_until["desk"] = hub._now() + 30.0
    conn.session.bind_turn("desk-deact", incoming_tp)
    conn.session._emit_stage("utterance_started", duration_ms=0, ok=True, frame_rms=123.4)
    hub._deactivate_node("desk", conn, now=hub._now(), notify_brain=True)
    ev_deact = await asyncio.wait_for(brain_q.get(), timeout=1.0)
    assert ev_deact is not None
    assert ev_deact.hang_up is True
    assert ev_deact.traceparent == incoming_tp
    assert [e.name for e in ev_deact.telemetry_events] == ["utterance_started"]
    assert brain_q.empty()
