from __future__ import annotations

import asyncio
import contextlib
import json
import logging
from collections.abc import AsyncIterator, Awaitable, Callable
from dataclasses import dataclass, field

import grpc
from grpc_health.v1 import health, health_pb2, health_pb2_grpc

from duq_voice.gen.duq.voice.v1 import voice_pb2, voice_pb2_grpc
from duq_voice.session import BareVoiceSession, WakeArbiter
from duq_voice.speech import (
    SAMPLE_RATE,
    OggOpusWriter,
    Recognizer,
    Synthesizer,
    TurnDetector,
    VadDetector,
    decode_ogg_opus,
    decode_wav_pcm,
    split_sentences,
)
from duq_voice.telemetry import new_traceparent, resolve_traceparent

_LOG = logging.getLogger("duq_voice")


@dataclass
class _ConnectedNode:
    session: BareVoiceSession
    down_queue: asyncio.Queue[voice_pb2.AudioDown | None]
    play_lock: asyncio.Lock = field(default_factory=asyncio.Lock)
    arbitration_lost: bool = False
    in_call: bool = False


class StreamHub:
    """Tracks active Stream connections by node and bridges Converse and Brain RPCs."""

    _WAKE_LEASE_S: float = 15.0
    _CALL_LEASE_S: float = 300.0
    _DEFAULT_RING_TIMEOUT_S: float = 30.0

    def __init__(
        self,
        *,
        recognizer: Recognizer,
        synthesizer: Synthesizer,
        vad_factory: Callable[[], VadDetector],
        turn_factory: Callable[[], TurnDetector],
        speaker_verifier: object | None = None,
        arbitration_ms: int = 150,
        rtt_margin_ms: int = 1200,
        barge_in_min_rms: float = 0.0,
        speech_min_rms: float = 0.0,
        emit_telemetry: Callable[[voice_pb2.TelemetryEvent], None] | None = None,
    ) -> None:
        self._recognizer = recognizer
        self._synthesizer = synthesizer
        self._vad_factory = vad_factory
        self._turn_factory = turn_factory
        self._speaker_verifier = speaker_verifier
        self._rtt_margin_ms = rtt_margin_ms
        self._barge_in_min_rms = barge_in_min_rms
        self._speech_min_rms = speech_min_rms
        self._emit_telemetry = emit_telemetry
        self._arbiter = WakeArbiter(arbitration_ms=arbitration_ms)
        self._nodes: dict[str, _ConnectedNode] = {}
        self._node_events: dict[str, asyncio.Event] = {}
        self._active_until: dict[str, float] = {}
        self._drop_until: dict[str, float] = {}
        self._brain_queue: asyncio.Queue[voice_pb2.BrainEvent | None] | None = None
        self._turn_seq: int = 0
        self._play_tasks: dict[str, asyncio.Task[None]] = {}
        self._ring_waiters: dict[str, asyncio.Future[tuple[str, str]]] = {}
        self._last_utterance_pcm: dict[str, bytes] = {}
        self._last_utterance_ts: dict[str, float] = {}
        self.last_active_node: str | None = None

    def _now(self) -> float:
        return asyncio.get_running_loop().time()

    def _bump_lease(self, node: str, duration: float) -> None:
        self._active_until[node] = max(self._active_until.get(node, 0.0), self._now() + duration)

    def _lease_for(self, conn: _ConnectedNode) -> float:
        return self._CALL_LEASE_S if conn.in_call else self._WAKE_LEASE_S

    def _is_node_live(self, node: str, conn: _ConnectedNode, now: float) -> bool:
        task = self._play_tasks.get(node)
        if conn.play_lock.locked() or (task is not None and not task.done()):
            return True
        if now < self._active_until.get(node, 0.0):
            return True
        conn.in_call = False
        return False

    def _other_live_node(self, except_node: str, now: float) -> str | None:
        for other_name, other_conn in self._nodes.items():
            if other_name != except_node and self._is_node_live(other_name, other_conn, now):
                return other_name
        return None

    def _deactivate_node(
        self,
        node: str,
        conn: _ConnectedNode,
        *,
        now: float,
        notify_brain: bool,
        lost_arbitration: bool = False,
    ) -> None:
        was_live = self._is_node_live(node, conn, now)
        conn.in_call = False
        conn.arbitration_lost = lost_arbitration
        self._active_until.pop(node, None)
        self._drop_until[node] = now + 1.5
        prev = self._play_tasks.pop(node, None)
        hang_tp = conn.session.traceparent
        hang_events = conn.session.drain_telemetry_events()
        conn.session.hang_up()
        if prev is not None and not prev.done():
            prev.cancel()
        conn.down_queue.put_nowait(
            voice_pb2.AudioDown(
                node=node,
                epoch=conn.session.epoch,
                control=voice_pb2.CONTROL_CLEAR,
            )
        )
        conn.down_queue.put_nowait(
            voice_pb2.AudioDown(
                node=node,
                epoch=conn.session.epoch,
                control=voice_pb2.CONTROL_STOP_MIC,
                hud=voice_pb2.HudState(phase=voice_pb2.HUD_PHASE_IDLE),
            )
        )
        if notify_brain and was_live:
            self._emit_brain_event(
                voice_pb2.BrainEvent(
                    node=node,
                    hang_up=True,
                    traceparent=resolve_traceparent(hang_tp) if hang_events else hang_tp,
                    telemetry_events=hang_events,
                )
            )

    def _deactivate_other_nodes(self, except_node: str, now: float) -> None:
        for other_name, other_conn in list(self._nodes.items()):
            if other_name != except_node and self._is_node_live(other_name, other_conn, now):
                self._deactivate_node(other_name, other_conn, now=now, notify_brain=True)

    def attach_brain(self) -> asyncio.Queue[voice_pb2.BrainEvent | None]:
        """Attach a new Brain stream queue, closing any stale previous stream."""
        old = self._brain_queue
        queue: asyncio.Queue[voice_pb2.BrainEvent | None] = asyncio.Queue()
        self._brain_queue = queue
        if old is not None:
            old.put_nowait(None)
        return queue

    def detach_brain(self, queue: asyncio.Queue[voice_pb2.BrainEvent | None]) -> None:
        """Detach the Brain stream queue if it is still the active one."""
        if self._brain_queue is queue:
            self._brain_queue = None

    def _emit_brain_event(self, event: voice_pb2.BrainEvent) -> None:
        if self._brain_queue is not None:
            self._brain_queue.put_nowait(event)

    def play_brain_command(self, cmd: voice_pb2.BrainCommand) -> None:
        """Execute a BrainCommand on the target node and emit playback_finished BrainEvent."""
        conn = self._nodes.get(cmd.node)
        if cmd.stop_mic or (cmd.end_call and not cmd.text.strip()):
            if conn is not None:
                conn.in_call = False
                self._active_until.pop(cmd.node, None)
                self._drop_until[cmd.node] = self._now() + 0.5
                conn.session.reset_utterance()
                conn.down_queue.put_nowait(
                    voice_pb2.AudioDown(
                        node=cmd.node,
                        epoch=conn.session.epoch,
                        control=voice_pb2.CONTROL_STOP_MIC,
                        hud=voice_pb2.HudState(
                            phase=voice_pb2.HUD_PHASE_IDLE,
                            status_text=cmd.status_text,
                        ),
                    )
                )
            return
        if cmd.status_text and not cmd.text.strip():
            if conn is not None:
                self._drop_until.pop(cmd.node, None)
                self._bump_lease(cmd.node, 30.0)
                conn.down_queue.put_nowait(
                    voice_pb2.AudioDown(
                        node=cmd.node,
                        epoch=conn.session.epoch,
                        hud=voice_pb2.HudState(
                            phase=voice_pb2.HUD_PHASE_THINKING,
                            status_text=cmd.status_text,
                        ),
                    )
                )
            return
        if conn is None or not cmd.text.strip():
            if conn is not None and conn.session._thinking:
                conn.session.clear_thinking()
                conn.down_queue.put_nowait(
                    voice_pb2.AudioDown(
                        node=cmd.node,
                        epoch=conn.session.epoch,
                        hud=voice_pb2.HudState(phase=voice_pb2.HUD_PHASE_IDLE),
                    )
                )
            play_tp = resolve_traceparent(cmd.traceparent)
            events = conn.session.drain_telemetry_events() if conn is not None else []
            self._emit_brain_event(
                voice_pb2.BrainEvent(
                    turn_id=cmd.turn_id,
                    node=cmd.node,
                    playback_finished=True,
                    interrupted=conn is None,
                    played_text="",
                    traceparent=play_tp,
                    telemetry_events=events,
                )
            )
            return

        self._drop_until.pop(cmd.node, None)
        self._bump_lease(cmd.node, self._lease_for(conn))
        prev = self._play_tasks.get(cmd.node)
        if prev is not None and not prev.done():
            conn.session.cancel_playback()
            prev.cancel()

        async def _run() -> None:
            with contextlib.suppress(asyncio.CancelledError):
                async with conn.play_lock:
                    conn.session.drain_telemetry_events()
                    play_tp = conn.session.bind_turn(cmd.turn_id, cmd.traceparent)
                    played = await conn.session.play_text(cmd.text, conn.down_queue.put_nowait)
                    interrupted = conn.session.last_interrupted
                    events = conn.session.drain_telemetry_events()
                    self._emit_brain_event(
                        voice_pb2.BrainEvent(
                            turn_id=cmd.turn_id,
                            node=cmd.node,
                            playback_finished=True,
                            interrupted=interrupted,
                            played_text=played,
                            traceparent=play_tp,
                            telemetry_events=events,
                        )
                    )
                    if cmd.end_call and not interrupted:
                        conn.in_call = False
                        self._active_until.pop(cmd.node, None)
                        self._drop_until[cmd.node] = self._now() + 0.5
                        conn.session.reset_utterance()
                        conn.down_queue.put_nowait(
                            voice_pb2.AudioDown(
                                node=cmd.node,
                                epoch=conn.session.epoch,
                                control=voice_pb2.CONTROL_STOP_MIC,
                                hud=voice_pb2.HudState(
                                    phase=voice_pb2.HUD_PHASE_IDLE,
                                    status_text=cmd.status_text,
                                ),
                            )
                        )
                    else:
                        self._bump_lease(cmd.node, self._lease_for(conn))

        self._play_tasks[cmd.node] = asyncio.create_task(_run())

    def register(self, node: str) -> _ConnectedNode:
        down_queue: asyncio.Queue[voice_pb2.AudioDown | None] = asyncio.Queue()

        async def on_utterance(
            text: str,
            traceparent: str,
            events: list[voice_pb2.TelemetryEvent],
        ) -> None:
            current = self._nodes.get(node)
            if current is not None:
                current.in_call = True
            self._turn_seq += 1
            turn_id = f"{node}-{self._turn_seq}"
            tp = resolve_traceparent(traceparent)
            if current is not None and current.session.traceparent == tp:
                current.session.bind_turn(turn_id, tp)
            self._emit_brain_event(
                voice_pb2.BrainEvent(
                    turn_id=turn_id,
                    node=node,
                    user_text=text,
                    traceparent=tp,
                    telemetry_events=events,
                )
            )

        def on_speaker_rejected() -> bool:
            current = self._nodes.get(node)
            if current is not None and not current.in_call:
                self._deactivate_node(node, current, now=self._now(), notify_brain=False)
                return True
            return False

        def is_call_confirmed() -> bool:
            current = self._nodes.get(node)
            return current is not None and current.in_call

        session = BareVoiceSession(
            node=node,
            recognizer=self._recognizer,
            synthesizer=self._synthesizer,
            vad=self._vad_factory(),
            turn_detector=self._turn_factory(),
            verify_speaker=self._verify_utterance if self._speaker_verifier is not None else None,
            verify_barge_speaker=(
                self._verify_barge_utterance if self._speaker_verifier is not None else None
            ),
            is_call_confirmed=is_call_confirmed,
            on_speaker_rejected=on_speaker_rejected,
            on_utterance_pcm=lambda pcm: self._record_utterance_pcm(node, pcm),
            on_user_turn=on_utterance,
            emit_fn=down_queue.put_nowait,
            emit_telemetry=self._emit_telemetry,
            rtt_margin_ms=self._rtt_margin_ms,
            barge_in_min_rms=self._barge_in_min_rms,
            speech_min_rms=self._speech_min_rms,
        )
        conn = _ConnectedNode(session=session, down_queue=down_queue)
        displaced = self._nodes.get(node)
        self._nodes[node] = conn
        if displaced is not None:
            displaced.session.cancel_playback()
            displaced.session.reset_utterance()
            displaced.down_queue.put_nowait(None)
        self.last_active_node = node
        ev = self._node_events.setdefault(node, asyncio.Event())
        ev.set()
        _LOG.info(json.dumps({"event": "node_stream_registered", "node": node}))
        return conn

    def unregister(self, node: str, expected: _ConnectedNode | None = None) -> None:
        current = self._nodes.get(node)
        if current is None or (expected is not None and current is not expected):
            return
        self._nodes.pop(node, None)
        self._active_until.pop(node, None)
        self._drop_until.pop(node, None)
        self._last_utterance_pcm.pop(node, None)
        self._last_utterance_ts.pop(node, None)
        _LOG.info(json.dumps({"event": "node_stream_unregistered", "node": node}))
        current.session.cancel_playback()
        current.session.reset_utterance()
        task = self._play_tasks.pop(node, None)
        if task is not None and not task.done():
            task.cancel()
        waiter = self._ring_waiters.pop(node, None)
        if waiter is not None and not waiter.done():
            waiter.set_result(("declined", node))
        if self.last_active_node == node:
            self.last_active_node = next(iter(self._nodes), None)
        ev = self._node_events.get(node)
        if ev is not None:
            ev.clear()

    async def wait_for_node(self, node: str, timeout: float = 5.0) -> bool:
        if node in self._nodes:
            return True
        ev = self._node_events.setdefault(node, asyncio.Event())
        try:
            await asyncio.wait_for(ev.wait(), timeout=timeout)
            return True
        except TimeoutError:
            return False

    async def _converse_on_conn(self, node: str, conn: _ConnectedNode, prompt: str) -> None:
        now = self._now()
        self._deactivate_other_nodes(node, now)
        self._drop_until.pop(node, None)
        conn.arbitration_lost = False
        conn.in_call = True
        self._active_until[node] = now + self._CALL_LEASE_S

        def emit(msg: voice_pb2.AudioDown) -> None:
            conn.down_queue.put_nowait(msg)

        async with conn.play_lock:
            conn.session.drain_telemetry_events()
            conn.session.bind_turn("", new_traceparent())
            try:
                await conn.session.play_text(prompt, emit)
            finally:
                conn.session.drain_telemetry_events()
                if not conn.session._utt_active:
                    conn.session._clear_telemetry_turn()
            if not conn.session.last_interrupted:
                self._active_until[node] = self._now() + self._CALL_LEASE_S
                conn.down_queue.put_nowait(
                    voice_pb2.AudioDown(
                        node=node,
                        epoch=conn.session.epoch,
                        control=voice_pb2.CONTROL_START_MIC,
                    )
                )

    def _start_background_converse(self, node: str, conn: _ConnectedNode, prompt: str) -> None:
        async def _run() -> None:
            with contextlib.suppress(asyncio.CancelledError):
                await self._converse_on_conn(node, conn, prompt)

        self._play_tasks[node] = asyncio.create_task(_run())

    async def start_converse(
        self, node: str, prompt: str, *, ring_timeout_s: float = _DEFAULT_RING_TIMEOUT_S
    ) -> bool:
        conn = self._nodes.get(node)
        if conn is None:
            return False
        if not self._is_node_live(node, conn, self._now()) or not conn.in_call:
            resp = await self.call(node, prompt, "", ring_timeout_s)
            return bool(resp.outcome == voice_pb2.CALL_OUTCOME_ACCEPTED)
        await self._converse_on_conn(node, conn, prompt)
        return True

    async def call(
        self,
        node: str,
        prompt: str,
        reason: str,
        timeout_s: float,
    ) -> voice_pb2.CallResponse:
        """Ring a specific connected node and wait for accept, decline, or timeout."""
        target_node = node.strip()
        conn = self._nodes.get(target_node) if target_node else None
        if conn is None:
            return voice_pb2.CallResponse(
                outcome=voice_pb2.CALL_OUTCOME_OFFLINE,
                node=target_node,
            )

        if self._is_node_live(target_node, conn, self._now()) and conn.in_call:
            self._start_background_converse(target_node, conn, prompt)
            return voice_pb2.CallResponse(
                outcome=voice_pb2.CALL_OUTCOME_ACCEPTED,
                node=target_node,
            )

        old_waiter = self._ring_waiters.pop(target_node, None)
        if old_waiter is not None and not old_waiter.done():
            old_waiter.cancel()

        loop = asyncio.get_running_loop()
        fut: asyncio.Future[tuple[str, str]] = loop.create_future()
        self._ring_waiters[target_node] = fut
        status_text = reason or "Incoming call from Duq"
        conn.down_queue.put_nowait(
            voice_pb2.AudioDown(
                node=target_node,
                epoch=conn.session.epoch,
                control=voice_pb2.CONTROL_RING,
                hud=voice_pb2.HudState(
                    phase=voice_pb2.HUD_PHASE_RINGING,
                    assistant_text=prompt,
                    status_text=status_text,
                ),
            )
        )

        try:
            outcome, _ = await asyncio.wait_for(fut, timeout=timeout_s)
            if outcome == "accepted":
                conn.in_call = True
                self._active_until[target_node] = self._now() + self._CALL_LEASE_S
                conn.down_queue.put_nowait(
                    voice_pb2.AudioDown(
                        node=target_node,
                        epoch=conn.session.epoch,
                        control=voice_pb2.CONTROL_START_MIC,
                    )
                )
                self._start_background_converse(target_node, conn, prompt)
                return voice_pb2.CallResponse(
                    outcome=voice_pb2.CALL_OUTCOME_ACCEPTED,
                    node=target_node,
                )
            return voice_pb2.CallResponse(
                outcome=voice_pb2.CALL_OUTCOME_DECLINED,
                node=target_node,
            )
        except TimeoutError:
            conn.down_queue.put_nowait(
                voice_pb2.AudioDown(
                    node=target_node,
                    epoch=conn.session.epoch,
                    control=voice_pb2.CONTROL_STOP_MIC,
                    hud=voice_pb2.HudState(phase=voice_pb2.HUD_PHASE_IDLE),
                )
            )
            return voice_pb2.CallResponse(
                outcome=voice_pb2.CALL_OUTCOME_NO_ANSWER,
                node=target_node,
            )
        finally:
            if self._ring_waiters.get(target_node) is fut:
                self._ring_waiters.pop(target_node, None)
            if not fut.done():
                fut.cancel()

    async def handle_audio_up(
        self, node: str, conn: _ConnectedNode, msg: voice_pb2.AudioUp
    ) -> None:
        if msg.client_error:
            self._emit_brain_event(
                voice_pb2.BrainEvent(
                    node=node,
                    client_error=msg.client_error[:512],
                )
            )
        if msg.call_accepted:
            self.last_active_node = node
            waiter = self._ring_waiters.pop(node, None)
            if waiter is not None and not waiter.done():
                waiter.set_result(("accepted", node))
            return
        if msg.call_declined:
            waiter = self._ring_waiters.pop(node, None)
            if waiter is not None and not waiter.done():
                waiter.set_result(("declined", node))
            conn.down_queue.put_nowait(
                voice_pb2.AudioDown(
                    node=node,
                    epoch=conn.session.epoch,
                    control=voice_pb2.CONTROL_STOP_MIC,
                    hud=voice_pb2.HudState(phase=voice_pb2.HUD_PHASE_IDLE),
                )
            )
            return
        now = self._now()
        if msg.hang_up:
            conn.in_call = False
            conn.arbitration_lost = False
            self._active_until.pop(node, None)
            self._drop_until[node] = now + 0.5
            ring_waiter = self._ring_waiters.pop(node, None)
            was_ringing = ring_waiter is not None and not ring_waiter.done()
            if ring_waiter is not None and not ring_waiter.done():
                ring_waiter.set_result(("declined", node))
            prev = self._play_tasks.pop(node, None)
            hang_tp = conn.session.traceparent
            hang_events = conn.session.drain_telemetry_events()
            conn.session.hang_up()
            if prev is not None and not prev.done():
                prev.cancel()
            conn.down_queue.put_nowait(
                voice_pb2.AudioDown(
                    node=node,
                    epoch=conn.session.epoch,
                    control=voice_pb2.CONTROL_STOP_MIC,
                    hud=voice_pb2.HudState(phase=voice_pb2.HUD_PHASE_IDLE),
                )
            )
            if not was_ringing:
                self._emit_brain_event(
                    voice_pb2.BrainEvent(
                        node=node,
                        hang_up=True,
                        traceparent=resolve_traceparent(hang_tp) if hang_events else hang_tp,
                        telemetry_events=hang_events,
                    )
                )
            return
        if msg.wake_score > 0:
            active_other = self._other_live_node(node, now)
            if active_other is not None:
                _LOG.info(
                    json.dumps(
                        {
                            "event": "wake_suppressed_active_node",
                            "node": node,
                            "active_node": active_other,
                        }
                    )
                )
                self._deactivate_node(
                    node,
                    conn,
                    now=now,
                    notify_brain=False,
                    lost_arbitration=True,
                )
                return
            self._drop_until.pop(node, None)
            conn.arbitration_lost = False
            conn.in_call = False
            if len(self._nodes) > 1:
                winner = await self._arbiter.submit(node, msg.wake_score, self.clear_node)
                if winner != node:
                    conn.arbitration_lost = True
                    return
            self._active_until[node] = self._now() + self._WAKE_LEASE_S
            self.last_active_node = node
            await conn.session.on_audio_up(msg)
            return
        if now < self._drop_until.get(node, 0.0):
            return
        if conn.arbitration_lost:
            conn.arbitration_lost = False
        if msg.opus_frame:
            if not self._is_node_live(node, conn, now):
                self._deactivate_other_nodes(node, now)
                conn.in_call = True
            self._active_until[node] = now + self._lease_for(conn)
            self.last_active_node = node
        elif self._is_node_live(node, conn, now):
            self._bump_lease(node, self._lease_for(conn))
            self.last_active_node = node
        await conn.session.on_audio_up(msg)

    def _record_utterance_pcm(self, node: str, pcm: bytes) -> None:
        self._last_utterance_pcm[node] = pcm
        self._last_utterance_ts[node] = self._now()

    def _verify_utterance(self, pcm: bytes) -> tuple[bool, float]:
        from duq_voice.speaker import SpeakerVerifier

        verifier = self._speaker_verifier
        if not isinstance(verifier, SpeakerVerifier) or not verifier.has_owner():
            return True, 1.0
        return verifier.verify(pcm)

    def _verify_barge_utterance(self, pcm: bytes) -> tuple[bool, float]:
        from duq_voice.speaker import SpeakerVerifier

        verifier = self._speaker_verifier
        if not isinstance(verifier, SpeakerVerifier) or not verifier.has_owner():
            return True, 1.0
        fn = getattr(verifier, "verify_barge_in", None)
        if callable(fn):
            res: tuple[bool, float] = fn(pcm)
            return res
        return self._verify_utterance(pcm)

    async def extract_voiceprint(
        self, audio: bytes, mime_type: str, node: str
    ) -> tuple[list[float], int]:
        from duq_voice.speaker import SpeakerVerifier

        verifier = self._speaker_verifier
        if not isinstance(verifier, SpeakerVerifier):
            raise RuntimeError("speaker verifier is not configured")
        if audio:
            mime = mime_type or "audio/ogg"
            if mime.startswith("audio/wav"):
                pcm, duration_ms = decode_wav_pcm(audio)
            elif mime.startswith("audio/pcm"):
                pcm = audio
                duration_ms = int((len(pcm) // 2) * 1000 / SAMPLE_RATE)
            else:
                pcm, duration_ms = decode_ogg_opus(audio)
        elif node:
            pcm = self._last_utterance_pcm.get(node, b"")
            duration_ms = int((len(pcm) // 2) * 1000 / SAMPLE_RATE)
        else:
            if self._last_utterance_pcm:
                best_key = max(
                    self._last_utterance_pcm,
                    key=lambda k: self._last_utterance_ts.get(k, 0.0),
                )
                pcm = self._last_utterance_pcm[best_key]
            else:
                pcm = b""
            duration_ms = int((len(pcm) // 2) * 1000 / SAMPLE_RATE)
        if not pcm or len(pcm) < 16000:
            raise ValueError("audio sample is too short (need >= 0.5s)")
        emb = await asyncio.to_thread(verifier.extract_embedding, pcm)
        return emb, duration_ms

    def set_owner_voiceprint(self, embedding: list[float], threshold: float) -> tuple[bool, int]:
        from duq_voice.speaker import SpeakerVerifier

        verifier = self._speaker_verifier
        if not isinstance(verifier, SpeakerVerifier):
            raise RuntimeError("speaker verifier is not configured")
        return verifier.set_owner_embedding(
            embedding,
            threshold=threshold if threshold > 0.0 else None,
        )

    async def clear_node(self, node: str) -> None:
        conn = self._nodes.get(node)
        if conn is not None:
            self._deactivate_node(
                node,
                conn,
                now=self._now(),
                notify_brain=False,
                lost_arbitration=True,
            )


class VoiceServiceServicer(voice_pb2_grpc.VoiceServiceServicer):
    """gRPC implementation of duq.voice.v1.VoiceService."""

    def __init__(
        self,
        *,
        recognizer: Recognizer,
        synthesizer: Synthesizer,
        hub: StreamHub,
        ensure_ready: Callable[[], Awaitable[None]] | None = None,
    ) -> None:
        self._recognizer = recognizer
        self._synthesizer = synthesizer
        self._hub = hub
        self._ensure_ready = ensure_ready

    async def Transcribe(
        self,
        request: voice_pb2.TranscribeRequest,
        context: grpc.aio.ServicerContext[
            voice_pb2.TranscribeRequest, voice_pb2.TranscribeResponse
        ],
    ) -> voice_pb2.TranscribeResponse:
        if self._ensure_ready is not None:
            await self._ensure_ready()
        mime = request.mime_type or "audio/ogg"
        if mime.startswith("audio/wav"):
            pcm, duration_ms = decode_wav_pcm(request.audio)
        elif mime.startswith("audio/pcm"):
            pcm = request.audio
            duration_ms = int((len(pcm) // 2) * 1000 / SAMPLE_RATE)
        else:
            pcm, duration_ms = decode_ogg_opus(request.audio)

        if len(pcm) >= 16000:
            self._hub._record_utterance_pcm("", pcm)
        text = await asyncio.to_thread(self._recognizer.transcribe_pcm, pcm)
        return voice_pb2.TranscribeResponse(text=text, duration_ms=duration_ms)

    async def Synthesize(
        self,
        request: voice_pb2.SynthesizeRequest,
        context: grpc.aio.ServicerContext[voice_pb2.SynthesizeRequest, voice_pb2.SynthesizeChunk],
    ) -> AsyncIterator[voice_pb2.SynthesizeChunk]:
        if self._ensure_ready is not None:
            await self._ensure_ready()
        sentences = split_sentences(request.text)
        fmt = request.format or "ogg_opus"
        if not sentences:
            empty_audio = b"" if fmt == "pcm_s16le" else OggOpusWriter().finish()
            yield voice_pb2.SynthesizeChunk(seq=1, audio=empty_audio, duration_ms=0, eof=True)
            return

        writer = None if fmt == "pcm_s16le" else OggOpusWriter()
        for idx, sentence in enumerate(sentences, start=1):
            pcm = await asyncio.to_thread(self._synthesizer.synthesize_pcm, sentence)
            duration_ms = int((len(pcm) // 2) * 1000 / SAMPLE_RATE)
            is_last = idx == len(sentences)
            if writer is None:
                audio = pcm
            else:
                audio = writer.write_pcm(pcm) + (writer.finish() if is_last else b"")
            yield voice_pb2.SynthesizeChunk(
                seq=idx,
                audio=audio,
                duration_ms=duration_ms,
                eof=is_last,
            )

    async def Converse(
        self,
        request: voice_pb2.ConverseRequest,
        context: grpc.aio.ServicerContext[voice_pb2.ConverseRequest, voice_pb2.ConverseResponse],
    ) -> voice_pb2.ConverseResponse:
        if self._ensure_ready is not None:
            await self._ensure_ready()
        started = await self._hub.start_converse(request.node, request.prompt)
        return voice_pb2.ConverseResponse(started=started, node=request.node)

    async def Call(
        self,
        request: voice_pb2.CallRequest,
        context: grpc.aio.ServicerContext[voice_pb2.CallRequest, voice_pb2.CallResponse],
    ) -> voice_pb2.CallResponse:
        if self._ensure_ready is not None:
            await self._ensure_ready()
        timeout_ms = request.timeout_ms or 30_000
        timeout_ms = max(1_000, min(60_000, timeout_ms))
        return await self._hub.call(
            node=request.node,
            prompt=request.prompt,
            reason=request.reason,
            timeout_s=timeout_ms / 1000.0,
        )

    async def Stream(
        self,
        request_iterator: AsyncIterator[voice_pb2.AudioUp],
        context: grpc.aio.ServicerContext[voice_pb2.AudioUp, voice_pb2.AudioDown],
    ) -> AsyncIterator[voice_pb2.AudioDown]:
        if self._ensure_ready is not None:
            await self._ensure_ready()
        registered_node: str | None = None
        conn: _ConnectedNode | None = None
        ready_ev = asyncio.Event()

        async def consume_up() -> None:
            nonlocal registered_node, conn
            try:
                async for msg in request_iterator:
                    if registered_node is None and msg.node:
                        registered_node = msg.node
                        conn = self._hub.register(msg.node)
                        ready_ev.set()
                    if conn is not None:
                        assert registered_node is not None
                        await self._hub.handle_audio_up(registered_node, conn, msg)
                if conn is not None:
                    await conn.down_queue.put(None)
            finally:
                ready_ev.set()

        up_task = asyncio.create_task(consume_up())
        try:
            await ready_ev.wait()
            if conn is None:
                return
            while True:
                item = await conn.down_queue.get()
                if item is None:
                    break
                yield item
        finally:
            up_task.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await up_task
            if registered_node is not None:
                self._hub.unregister(registered_node, conn)

    async def Brain(
        self,
        request_iterator: AsyncIterator[voice_pb2.BrainCommand],
        context: grpc.aio.ServicerContext[voice_pb2.BrainCommand, voice_pb2.BrainEvent],
    ) -> AsyncIterator[voice_pb2.BrainEvent]:
        brain_queue = self._hub.attach_brain()

        async def consume_commands() -> None:
            async for cmd in request_iterator:
                self._hub.play_brain_command(cmd)
            await brain_queue.put(None)

        cmd_task = asyncio.create_task(consume_commands())
        try:
            while True:
                item = await brain_queue.get()
                if item is None:
                    break
                yield item
        finally:
            cmd_task.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await cmd_task
            self._hub.detach_brain(brain_queue)

    async def ExtractVoiceprint(
        self,
        request: voice_pb2.ExtractVoiceprintRequest,
        context: grpc.aio.ServicerContext[
            voice_pb2.ExtractVoiceprintRequest, voice_pb2.ExtractVoiceprintResponse
        ],
    ) -> voice_pb2.ExtractVoiceprintResponse:
        if self._ensure_ready is not None:
            await self._ensure_ready()
        try:
            embedding, duration_ms = await self._hub.extract_voiceprint(
                request.audio, request.mime_type, request.node
            )
        except ValueError as exc:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, str(exc))
            raise AssertionError("unreachable") from exc
        except RuntimeError as exc:
            await context.abort(grpc.StatusCode.FAILED_PRECONDITION, str(exc))
            raise AssertionError("unreachable") from exc
        return voice_pb2.ExtractVoiceprintResponse(embedding=embedding, duration_ms=duration_ms)

    async def SetOwnerVoiceprint(
        self,
        request: voice_pb2.SetOwnerVoiceprintRequest,
        context: grpc.aio.ServicerContext[
            voice_pb2.SetOwnerVoiceprintRequest, voice_pb2.SetOwnerVoiceprintResponse
        ],
    ) -> voice_pb2.SetOwnerVoiceprintResponse:
        if self._ensure_ready is not None:
            await self._ensure_ready()
        try:
            active, dim = self._hub.set_owner_voiceprint(list(request.embedding), request.threshold)
        except ValueError as exc:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, str(exc))
            raise AssertionError("unreachable") from exc
        except RuntimeError as exc:
            await context.abort(grpc.StatusCode.FAILED_PRECONDITION, str(exc))
            raise AssertionError("unreachable") from exc
        return voice_pb2.SetOwnerVoiceprintResponse(active=active, dim=dim)


_GRPC_SERVER_OPTIONS: tuple[tuple[str, int], ...] = (
    ("grpc.keepalive_time_ms", 20_000),
    ("grpc.keepalive_timeout_ms", 5_000),
    ("grpc.keepalive_permit_without_calls", 1),
    ("grpc.http2.min_ping_interval_without_data_ms", 5_000),
    ("grpc.http2.max_pings_without_data", 0),
)


async def create_grpc_server(
    *,
    addr: str,
    recognizer: Recognizer,
    synthesizer: Synthesizer,
    hub: StreamHub,
    ensure_ready: Callable[[], Awaitable[None]] | None = None,
) -> tuple[grpc.aio.Server, int]:
    """Create and bind an async gRPC server with VoiceService and Health."""
    server = grpc.aio.server(options=_GRPC_SERVER_OPTIONS)
    servicer = VoiceServiceServicer(
        recognizer=recognizer,
        synthesizer=synthesizer,
        hub=hub,
        ensure_ready=ensure_ready,
    )
    voice_pb2_grpc.add_VoiceServiceServicer_to_server(servicer, server)  # type: ignore[no-untyped-call]
    health_servicer = health.aio.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    await health_servicer.set("", health_pb2.HealthCheckResponse.SERVING)
    await health_servicer.set("duq.voice.v1.VoiceService", health_pb2.HealthCheckResponse.SERVING)

    listen_addr = f"0.0.0.0{addr}" if addr.startswith(":") else addr
    port = server.add_insecure_port(listen_addr)
    return server, port
