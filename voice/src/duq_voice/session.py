from __future__ import annotations

import asyncio
import contextlib
from collections.abc import Awaitable, Callable
from dataclasses import dataclass

from duq_voice.gen.duq.voice.v1 import voice_pb2
from duq_voice.speech import (
    Recognizer,
    Synthesizer,
    TurnDetector,
    VadDetector,
    decode_opus_frame,
    pcm_to_opus_frames,
    split_clauses,
)

SleepFn = Callable[[float], Awaitable[None]]
NowMsFn = Callable[[], float]


def _default_now_ms() -> float:
    return asyncio.get_running_loop().time() * 1000.0


class SpeculationGate:
    """Pre-synthesizes the first completed clause (>=12 chars) before turn commit."""

    def __init__(self, synthesizer: Synthesizer) -> None:
        self._synthesizer = synthesizer
        self._cached_clause: str | None = None
        self._cached_frames: list[bytes] = []

    async def on_partial_text(self, text: str) -> None:
        clauses = split_clauses(text, min_chars=12)
        if not clauses:
            return
        first = clauses[0]
        if self._cached_clause == first:
            return
        pcm = self._synthesizer.synthesize_pcm(first)
        self._cached_clause = first
        self._cached_frames = pcm_to_opus_frames(pcm)

    def has_presynthesized(self, text: str) -> bool:
        clauses = split_clauses(text, min_chars=12)
        return bool(clauses and self._cached_clause == clauses[0])

    def consume_for_commit(self, text: str) -> list[bytes]:
        clauses = split_clauses(text, min_chars=12)
        if not clauses:
            return []
        frames: list[bytes] = []
        start_idx = 0
        if self._cached_clause == clauses[0]:
            frames.extend(self._cached_frames)
            self._cached_clause = None
            self._cached_frames = []
            start_idx = 1
        for clause in clauses[start_idx:]:
            pcm = self._synthesizer.synthesize_pcm(clause)
            frames.extend(pcm_to_opus_frames(pcm))
        return frames


@dataclass
class _ClauseSpan:
    text: str
    start_seq: int
    end_seq: int


class BareVoiceSession:
    """Full-duplex voice session with 20 ms Opus pacing and two-phase cough-safe barge-in."""

    def __init__(
        self,
        *,
        node: str,
        recognizer: Recognizer,
        synthesizer: Synthesizer,
        vad: VadDetector,
        turn_detector: TurnDetector,
        on_user_utterance: Callable[[str], Awaitable[str]] | None = None,
        on_barge_in_cancel: Callable[[str], Awaitable[None]] | None = None,
        emit_fn: Callable[[voice_pb2.AudioDown], None] | None = None,
        sleep_fn: SleepFn = asyncio.sleep,
        now_ms_fn: NowMsFn = _default_now_ms,
        rtt_margin_ms: int = 400,
        rtt_ms: float = 0.0,
    ) -> None:
        self.node = node
        self.epoch: int = 1
        self.sent_seq: int = 0
        self.ack_down_seq: int = 0
        self.last_interrupted: bool = False
        self.rtt_ms = rtt_ms
        self.rtt_margin_ms = rtt_margin_ms

        self._recognizer = recognizer
        self._synthesizer = synthesizer
        self._vad = vad
        self._turn_detector = turn_detector
        self._on_user_utterance = on_user_utterance
        self._on_barge_in_cancel = on_barge_in_cancel
        self._sleep = sleep_fn
        self._now_ms = now_ms_fn

        self._playing = False
        self._held = False
        self._emit_fn: Callable[[voice_pb2.AudioDown], None] | None = emit_fn
        self._clause_spans: list[_ClauseSpan] = []

        self._ack_event = asyncio.Event()
        self._resume_event = asyncio.Event()
        self._resume_event.set()
        self._cancel_event = asyncio.Event()

        # Two-phase barge-in state (32 ms VAD windows)
        self._speech_windows: int = 0
        self._speech_started_ms: float | None = None
        self._speech_pcm = bytearray()

        # User utterance collection state when not playing
        self._utt_active = False
        self._utt_pcm = bytearray()
        self._utt_silence_ms: float = 0.0
        self._reply_task: asyncio.Task[None] | None = None

    def played_text_for_ack(self, ack_seq: int | None = None) -> str:
        """Compute actually played text from ack_down_seq."""
        seq = self.ack_down_seq if ack_seq is None else ack_seq
        if seq <= 0 or not self._clause_spans:
            return ""
        played: list[str] = []
        for span in self._clause_spans:
            if seq >= span.start_seq:
                played.append(span.text)
        return " ".join(played)

    def cancel_playback(self) -> None:
        """Signal any active play_text call to stop immediately."""
        self._cancel_event.set()
        self._resume_event.set()
        self._ack_event.set()

    async def _synth_clause_frames(
        self,
        idx: int,
        clause: str,
        speculation_gate: SpeculationGate | None,
    ) -> list[bytes]:
        if (
            idx == 0
            and speculation_gate is not None
            and speculation_gate.has_presynthesized(clause)
        ):
            return speculation_gate.consume_for_commit(clause)
        pcm = await asyncio.to_thread(self._synthesizer.synthesize_pcm, clause)
        return pcm_to_opus_frames(pcm)

    async def play_text(
        self,
        text: str,
        emit: Callable[[voice_pb2.AudioDown], None],
        speculation_gate: SpeculationGate | None = None,
    ) -> str:
        """Synthesize and pace 20 ms Opus frames for text, respecting credit & barge-in."""
        self.last_interrupted = False
        clauses = split_clauses(text, min_chars=12)
        if not clauses:
            return ""

        self._playing = True
        self._held = False
        self._emit_fn = emit
        self._cancel_event.clear()
        self._resume_event.set()
        self._clause_spans = []
        play_epoch = self.epoch

        next_task: asyncio.Task[list[bytes]] | None = None
        seq_cursor = self.sent_seq

        try:
            for idx, clause in enumerate(clauses):
                if self._cancel_event.is_set() or self.epoch != play_epoch:
                    self.last_interrupted = True
                    break

                if next_task is not None:
                    c_frames = await next_task
                    next_task = None
                else:
                    c_frames = await self._synth_clause_frames(idx, clause, speculation_gate)

                if idx + 1 < len(clauses) and not self._cancel_event.is_set():
                    next_task = asyncio.create_task(
                        self._synth_clause_frames(idx + 1, clauses[idx + 1], speculation_gate)
                    )

                if not c_frames:
                    continue

                start_seq = seq_cursor + 1
                end_seq = seq_cursor + len(c_frames)
                self._clause_spans.append(
                    _ClauseSpan(text=clause, start_seq=start_seq, end_seq=end_seq)
                )
                seq_cursor = end_seq

                for frame in c_frames:
                    if self._cancel_event.is_set() or self.epoch != play_epoch:
                        self.last_interrupted = True
                        break

                    # Wait if held (96 ms cough hold)
                    while self._held and not self._cancel_event.is_set():
                        await self._resume_event.wait()

                    if self._cancel_event.is_set() or self.epoch != play_epoch:
                        self.last_interrupted = True
                        break

                    # TCP pacing: (sent_seq - ack_down_seq) * 20 <= rtt_ms + rtt_margin_ms
                    while (
                        (self.sent_seq - self.ack_down_seq) * 20
                        > (self.rtt_ms + self.rtt_margin_ms)
                        and not self._cancel_event.is_set()
                        and self.epoch == play_epoch
                    ):
                        self._ack_event.clear()
                        await self._ack_event.wait()

                    if self._cancel_event.is_set() or self.epoch != play_epoch:
                        self.last_interrupted = True
                        break

                    self.sent_seq += 1
                    emit(
                        voice_pb2.AudioDown(
                            node=self.node,
                            epoch=play_epoch,
                            seq=self.sent_seq,
                            opus_frame=frame,
                        )
                    )
                    await self._sleep(0.02)

                if self.last_interrupted:
                    break
        finally:
            if next_task is not None and not next_task.done():
                next_task.cancel()
                with contextlib.suppress(asyncio.CancelledError):
                    await next_task
            if self.epoch == play_epoch:
                self._playing = False
                self._held = False

        return self.played_text_for_ack()

    async def on_audio_up(self, msg: voice_pb2.AudioUp) -> None:
        """Process incoming AudioUp frame, ack pacing, and two-phase barge-in."""
        if msg.ack_down_seq > self.ack_down_seq:
            self.ack_down_seq = msg.ack_down_seq
            self._ack_event.set()

        if not msg.opus_frame:
            return

        pcm = decode_opus_frame(msg.opus_frame)
        is_speech = self._vad.is_speech(pcm)
        now = self._now_ms()

        if not self._playing:
            if is_speech:
                if not self._utt_active:
                    self._utt_active = True
                    self._utt_pcm.clear()
                self._utt_pcm.extend(pcm)
                self._utt_silence_ms = 0.0
            elif self._utt_active:
                self._utt_pcm.extend(pcm)
                self._utt_silence_ms += 20.0
                if (
                    self._utt_silence_ms >= 200.0
                    and await asyncio.to_thread(
                        self._turn_detector.is_complete, bytes(self._utt_pcm)
                    )
                ) or self._utt_silence_ms >= 1000.0:
                    utt = bytes(self._utt_pcm)
                    self._utt_active = False
                    self._utt_pcm.clear()
                    self._utt_silence_ms = 0.0
                    user_text = (
                        await asyncio.to_thread(self._recognizer.transcribe_pcm, utt)
                    ).strip()
                    if user_text and self._on_user_utterance is not None:
                        if self._reply_task is not None and not self._reply_task.done():
                            self._reply_task.cancel()
                        self._reply_task = asyncio.create_task(self._run_turn(user_text))
            return

        if is_speech:
            if self._speech_started_ms is None:
                self._speech_started_ms = now
            self._speech_windows += 1
            self._speech_pcm.extend(pcm)

            # Phase 1: 3 VAD speech windows (96 ms) -> CONTROL_HOLD
            if self._speech_windows == 3 and not self._held:
                self._held = True
                self._resume_event.clear()
                if self._emit_fn is not None:
                    self._emit_fn(
                        voice_pb2.AudioDown(
                            node=self.node,
                            epoch=self.epoch,
                            control=voice_pb2.CONTROL_HOLD,
                        )
                    )

            # Phase 2: >= 240 ms -> commit barge-in
            elapsed_ms = now - self._speech_started_ms
            if elapsed_ms >= 240.0 or self._speech_windows >= 8:
                await self._commit_barge_in()
        else:
            if self._held:
                # Cough check: stopped before 240 ms with 0 recognized words -> RESUME
                elapsed_ms = (
                    now - self._speech_started_ms if self._speech_started_ms is not None else 0.0
                )
                words = (
                    await asyncio.to_thread(
                        self._recognizer.transcribe_pcm, bytes(self._speech_pcm)
                    )
                ).strip()
                if elapsed_ms < 240.0 and not words:
                    self._held = False
                    self._speech_windows = 0
                    self._speech_started_ms = None
                    self._speech_pcm.clear()
                    if self._emit_fn is not None:
                        self._emit_fn(
                            voice_pb2.AudioDown(
                                node=self.node,
                                epoch=self.epoch,
                                control=voice_pb2.CONTROL_RESUME,
                            )
                        )
                    self._resume_event.set()
                else:
                    await self._commit_barge_in()
            else:
                self._speech_windows = 0
                self._speech_started_ms = None
                self._speech_pcm.clear()

    async def _run_turn(self, user_text: str) -> None:
        if self._on_user_utterance is None:
            return
        with contextlib.suppress(asyncio.CancelledError):
            reply = await self._on_user_utterance(user_text)
            if reply.strip() and self._emit_fn is not None:
                await self.play_text(reply, self._emit_fn)

    async def _commit_barge_in(self) -> None:
        played = self.played_text_for_ack()
        self.epoch += 1
        self._playing = False
        self._cancel_event.set()
        self._held = False
        self._resume_event.set()
        self._ack_event.set()
        if len(self._speech_pcm) > 0:
            self._utt_active = True
            self._utt_pcm = bytearray(self._speech_pcm)
            self._utt_silence_ms = 0.0
        self._speech_windows = 0
        self._speech_started_ms = None
        self._speech_pcm.clear()

        if self._emit_fn is not None:
            self._emit_fn(
                voice_pb2.AudioDown(
                    node=self.node,
                    epoch=self.epoch,
                    control=voice_pb2.CONTROL_CLEAR,
                )
            )
        if self._on_barge_in_cancel is not None:
            await self._on_barge_in_cancel(played)


@dataclass
class _WakeCandidate:
    node: str
    score: float
    on_clear: Callable[[str], Awaitable[None]]


class WakeArbiter:
    """150 ms multi-node wake-word arbiter picking highest wake_score."""

    def __init__(
        self,
        *,
        arbitration_ms: int = 150,
        sleep_fn: SleepFn = asyncio.sleep,
        now_ms_fn: NowMsFn = _default_now_ms,
    ) -> None:
        self._arbitration_ms = arbitration_ms
        self._sleep = sleep_fn
        self._now_ms = now_ms_fn
        self._candidates: list[_WakeCandidate] = []
        self._window_future: asyncio.Future[str] | None = None
        self._window_task: asyncio.Task[None] | None = None

    async def submit(
        self,
        node: str,
        wake_score: float,
        on_clear: Callable[[str], Awaitable[None]],
    ) -> str:
        """Submit a wake candidate and wait for the arbitration window winner."""
        self._candidates.append(_WakeCandidate(node=node, score=wake_score, on_clear=on_clear))
        if self._window_future is None:
            loop = asyncio.get_running_loop()
            self._window_future = loop.create_future()
            self._window_task = asyncio.create_task(self._run_window(self._window_future))
        winner = await self._window_future
        return winner

    async def _run_window(self, fut: asyncio.Future[str]) -> None:
        await self._sleep(self._arbitration_ms / 1000.0)
        candidates = list(self._candidates)
        self._candidates.clear()
        self._window_future = None

        winner = max(candidates, key=lambda c: c.score)
        for cand in candidates:
            if cand.node != winner.node:
                await cand.on_clear(cand.node)
        if not fut.done():
            fut.set_result(winner.node)
