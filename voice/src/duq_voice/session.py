from __future__ import annotations

import asyncio
import contextlib
import json
import logging
import re
from collections import deque
from collections.abc import Awaitable, Callable
from dataclasses import dataclass

from duq_voice.gen.duq.voice.v1 import voice_pb2
from duq_voice.speech import (
    SAMPLE_RATE,
    OpusFrameDecoder,
    Recognizer,
    SpeechDenoiser,
    Synthesizer,
    TurnDetector,
    VadDetector,
    pcm_rms,
    pcm_to_opus_frames,
    split_clauses,
)

SleepFn = Callable[[float], Awaitable[None]]
NowMsFn = Callable[[], float]

_MAX_UTT_BYTES = SAMPLE_RATE * 2 * 20
_UTT_IDLE_FLUSH_MS = 1200.0
_LOG = logging.getLogger("duq_voice")
_BREATH_FILLERS = frozenset(
    {
        "oh",
        "ah",
        "uh",
        "um",
        "mm",
        "hm",
        "hmm",
        "mm hmm",
        "\u044d\u0445",
        "\u043e\u0445",
        "\u0430\u0445",
        "\u044d\u043c",
        "\u0445\u043c",
        "\u043c\u043c",
    }
)


def _default_now_ms() -> float:
    return asyncio.get_running_loop().time() * 1000.0


def _normalize_speech(text: str) -> str:
    return " ".join(re.findall(r"\w+", text.lower().replace("\u0451", "\u0435")))


@dataclass
class _ClauseSpan:
    text: str
    start_seq: int
    end_seq: int


class BareVoiceSession:
    """Full-duplex voice session with 20 ms Opus pacing and two-phase cough-safe barge-in."""

    _MIN_TURN_SILENCE_MS: float = 700.0
    _TURN_PROBE_TAIL_BYTES: int = 5 * 640
    _MAX_TURN_SILENCE_MS: float = 2200.0
    _BARGE_PREROLL_FRAMES: int = 5
    _PREBUFFER_FRAMES: int = 8
    _MAX_CONSONANT_GAP_FRAMES: int = 4
    _UTT_PREROLL_FRAMES: int = 20
    _ONSET_PEAK_FRAMES: int = 5
    _NOISE_EMA_ALPHA: float = 0.04
    _ONSET_SNR: float = 2.0
    _SUSTAIN_SNR: float = 1.5

    def __init__(
        self,
        *,
        node: str,
        recognizer: Recognizer,
        synthesizer: Synthesizer,
        vad: VadDetector,
        turn_detector: TurnDetector,
        denoiser: SpeechDenoiser | None = None,
        verify_speaker: Callable[[bytes], tuple[bool, float]] | None = None,
        on_speaker_rejected: Callable[[], bool] | None = None,
        on_utterance_pcm: Callable[[bytes], None] | None = None,
        on_user_utterance: Callable[[str], Awaitable[None]] | None = None,
        on_barge_in_cancel: Callable[[str], Awaitable[None]] | None = None,
        emit_fn: Callable[[voice_pb2.AudioDown], None] | None = None,
        sleep_fn: SleepFn = asyncio.sleep,
        now_ms_fn: NowMsFn = _default_now_ms,
        rtt_margin_ms: int = 1200,
        rtt_ms: float = 0.0,
        barge_in_min_rms: float = 0.0,
        speech_min_rms: float = 0.0,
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
        self._denoiser = denoiser
        self._verify_speaker = verify_speaker
        self._on_speaker_rejected = on_speaker_rejected
        self._on_utterance_pcm = on_utterance_pcm
        self._on_user_utterance = on_user_utterance
        self._on_barge_in_cancel = on_barge_in_cancel
        self._sleep = sleep_fn
        self._now_ms = now_ms_fn

        self._playing = False
        self._held = False
        self._emit_fn: Callable[[voice_pb2.AudioDown], None] | None = emit_fn
        self._clause_spans: list[_ClauseSpan] = []
        self._current_play_text: str = ""
        self._barge_played_text: str | None = None

        self._ack_event = asyncio.Event()
        self._resume_event = asyncio.Event()
        self._resume_event.set()
        self._cancel_event = asyncio.Event()

        # Two-phase barge-in state (32 ms VAD windows)
        self._speech_windows: int = 0
        self._speech_started_ms: float | None = None
        self._speech_pcm = bytearray()
        self._speech_raw_pcm = bytearray()
        self._barge_preroll: deque[bytes] = deque(maxlen=self._BARGE_PREROLL_FRAMES)
        self._low_rms_frames: int = 0
        self._barge_in_min_rms = barge_in_min_rms
        self._speech_min_rms = speech_min_rms
        self._noise_rms: float = speech_min_rms * 0.5
        self._diag_frames: int = 0
        self._diag_vad_frames: int = 0
        self._diag_max_rms: float = 0.0

        # User utterance collection state when not playing
        self._opus_decoder = OpusFrameDecoder()
        self._utt_active = False
        self._utt_pcm = bytearray()
        self._utt_voiced_raw_pcm = bytearray()
        self._utt_voiced_pcm = bytearray()
        self._utt_preroll: deque[bytes] = deque(maxlen=self._UTT_PREROLL_FRAMES)
        self._utt_preroll_rms: deque[float] = deque(maxlen=self._ONSET_PEAK_FRAMES)
        self._utt_speech_bytes: int = 0
        self._utt_silence_ms: float = 0.0
        self._turn_checked: bool = False
        self._last_utt_frame_ms: float = 0.0
        self._utt_flush_task: asyncio.Task[None] | None = None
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

    def hang_up(self) -> None:
        """Immediately abort active playback, reply task, and utterance capture on user hang-up."""
        self.ack_down_seq = self.sent_seq
        self._current_play_text = ""
        self._barge_played_text = None
        self.epoch += 1
        self.last_interrupted = True
        self._playing = False
        self._held = False
        self.cancel_playback()
        self.reset_utterance()
        if self._reply_task is not None and not self._reply_task.done():
            self._reply_task.cancel()
        self._reply_task = None

    def _emit_hud(
        self,
        phase: voice_pb2.HudPhase,
        *,
        user_text: str = "",
        assistant_text: str = "",
        status_text: str = "",
    ) -> None:
        if self._emit_fn is not None:
            self._emit_fn(
                voice_pb2.AudioDown(
                    node=self.node,
                    epoch=self.epoch,
                    hud=voice_pb2.HudState(
                        phase=phase,
                        user_text=user_text,
                        assistant_text=assistant_text,
                        status_text=status_text,
                    ),
                )
            )

    def _cancel_utt_flush(self) -> None:
        if (
            self._utt_flush_task is not None
            and not self._utt_flush_task.done()
            and self._utt_flush_task is not asyncio.current_task()
        ):
            self._utt_flush_task.cancel()
        self._utt_flush_task = None

    def reset_utterance(self) -> None:
        """Clear any in-progress user utterance buffer when mic closes."""
        self._cancel_utt_flush()
        self._utt_active = False
        self._utt_pcm.clear()
        self._utt_voiced_raw_pcm.clear()
        self._utt_voiced_pcm.clear()
        self._utt_speech_bytes = 0
        self._utt_silence_ms = 0.0
        self._turn_checked = False
        self._barge_preroll.clear()
        self._utt_preroll.clear()
        self._utt_preroll_rms.clear()
        self._opus_decoder.reset()
        if self._denoiser is not None:
            self._denoiser.reset()
        vad_reset = getattr(self._vad, "reset", None)
        if callable(vad_reset):
            vad_reset()

    async def _synth_clause_frames(self, clause: str) -> list[bytes]:
        pcm = await asyncio.to_thread(self._synthesizer.synthesize_pcm, clause)
        return pcm_to_opus_frames(pcm)

    async def _pace_sleep(self, seconds: float) -> None:
        if seconds <= 0:
            return
        if self._sleep is asyncio.sleep:
            with contextlib.suppress(TimeoutError):
                await asyncio.wait_for(self._cancel_event.wait(), timeout=seconds)
            return

        async def _do_sleep() -> None:
            await self._sleep(seconds)

        sleep_task = asyncio.create_task(_do_sleep())
        cancel_task = asyncio.create_task(self._cancel_event.wait())
        done, pending = await asyncio.wait(
            {sleep_task, cancel_task},
            return_when=asyncio.FIRST_COMPLETED,
        )
        for task in pending:
            task.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await task
        for task in done:
            await task

    async def play_text(
        self,
        text: str,
        emit: Callable[[voice_pb2.AudioDown], None],
    ) -> str:
        """Synthesize and pace 20 ms Opus frames for text, respecting credit & barge-in."""
        self.last_interrupted = False
        self._barge_played_text = None
        clauses = split_clauses(text, min_chars=12)
        if not clauses:
            return ""

        self._cancel_utt_flush()
        self._playing = True
        self._held = False
        self._emit_fn = emit
        self._cancel_event.clear()
        self._resume_event.set()
        self._clause_spans = []
        self._current_play_text = text
        play_epoch = self.epoch

        next_task: asyncio.Task[list[bytes]] | None = None
        self.ack_down_seq = self.sent_seq
        seq_cursor = self.sent_seq
        credit_frames = max(1, int((self.rtt_ms + self.rtt_margin_ms) // 20))
        prebuffer = min(self._PREBUFFER_FRAMES, credit_frames)
        emitted_in_play = 0
        paced_frames = 0
        pace_origin_ms: float | None = None

        try:
            for idx, clause in enumerate(clauses):
                if self._cancel_event.is_set() or self.epoch != play_epoch:
                    self.last_interrupted = True
                    break

                if next_task is not None:
                    c_frames = await next_task
                    next_task = None
                else:
                    c_frames = await self._synth_clause_frames(clause)

                if idx + 1 < len(clauses) and not self._cancel_event.is_set():
                    next_task = asyncio.create_task(self._synth_clause_frames(clauses[idx + 1]))

                if not c_frames:
                    continue

                emit(
                    voice_pb2.AudioDown(
                        node=self.node,
                        epoch=play_epoch,
                        hud=voice_pb2.HudState(
                            phase=voice_pb2.HUD_PHASE_SPEAKING,
                            assistant_text=clause,
                        ),
                    )
                )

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

                    wait_started = self._now_ms()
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

                    waited_ms = self._now_ms() - wait_started
                    if pace_origin_ms is not None and waited_ms > 0:
                        pace_origin_ms += waited_ms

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
                    emitted_in_play += 1
                    if emitted_in_play < prebuffer:
                        continue
                    if pace_origin_ms is None:
                        pace_origin_ms = self._now_ms()
                    paced_frames += 1
                    delay_s = (pace_origin_ms + paced_frames * 20.0 - self._now_ms()) / 1000.0
                    if delay_s > 0:
                        await self._pace_sleep(delay_s)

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
                self._current_play_text = ""

        if self._cancel_event.is_set():
            played = (
                self._barge_played_text
                if self._barge_played_text is not None
                else self.played_text_for_ack()
            )
            self._barge_played_text = None
        else:
            played = self.played_text_for_ack()
        if not self.last_interrupted and self.epoch == play_epoch:
            played = played or text
            emit(
                voice_pb2.AudioDown(
                    node=self.node,
                    epoch=play_epoch,
                    hud=voice_pb2.HudState(
                        phase=voice_pb2.HUD_PHASE_IDLE,
                        assistant_text=played,
                    ),
                )
            )
        return played

    def _is_echo_or_empty(self, words: str) -> bool:
        norm_words = _normalize_speech(words)
        if len(norm_words) < 2 or norm_words in _BREATH_FILLERS:
            return True
        norm_ast = _normalize_speech(self._current_play_text)
        if not norm_ast:
            return False
        if norm_words in norm_ast:
            return True
        ast_tokens = norm_ast.split()
        word_tokens = [w for w in norm_words.split() if len(w) >= 2]
        return bool(word_tokens) and all(
            any(at.startswith(wt) or (len(at) >= 3 and wt.startswith(at)) for at in ast_tokens)
            for wt in word_tokens
        )

    def _log_event(self, event: str, **fields: object) -> None:
        if _LOG.isEnabledFor(logging.INFO):
            _LOG.info(json.dumps({"event": event, "node": self.node, **fields}))

    def _verify_utterance_candidates(
        self, utt: bytes, voiced_raw: bytes, voiced_denoised: bytes
    ) -> tuple[bool, float]:
        assert self._verify_speaker is not None
        checked = False
        best_score = -1.0
        if len(voiced_raw) >= 16000:
            checked = True
            matched, score = self._verify_speaker(voiced_raw)
            best_score = max(best_score, score)
            if matched:
                return True, best_score
        if len(voiced_denoised) >= 16000 and voiced_denoised != voiced_raw:
            checked = True
            matched, score = self._verify_speaker(voiced_denoised)
            best_score = max(best_score, score)
            if matched:
                return True, best_score
        if not checked:
            return self._verify_speaker(utt)
        return False, best_score

    async def _finalize_utterance(self) -> None:
        self._cancel_utt_flush()
        if not self._utt_active:
            return
        utt = bytes(self._utt_pcm)
        speech_end = min(len(utt), self._utt_speech_bytes)
        verify_utt = utt[:speech_end] if speech_end > 0 else utt
        voiced_raw = bytes(self._utt_voiced_raw_pcm)
        voiced_denoised = bytes(self._utt_voiced_pcm)
        self._utt_active = False
        self._utt_pcm.clear()
        self._utt_voiced_raw_pcm.clear()
        self._utt_voiced_pcm.clear()
        self._utt_silence_ms = 0.0
        enroll_pcm = voiced_raw if len(voiced_raw) >= 16000 else utt
        if self._on_utterance_pcm is not None and len(enroll_pcm) >= 16000:
            self._on_utterance_pcm(enroll_pcm)
        if self._verify_speaker is not None and (
            len(voiced_raw) >= 16000 or len(voiced_denoised) >= 16000 or len(verify_utt) >= 16000
        ):
            matched, score = await asyncio.to_thread(
                self._verify_utterance_candidates, verify_utt, voiced_raw, voiced_denoised
            )
            self._log_event(
                "speaker_verified",
                matched=matched,
                score=round(score, 3),
                pcm_bytes=len(utt),
                voiced_raw_bytes=len(voiced_raw),
            )
            if not matched:
                if self._on_speaker_rejected is not None and self._on_speaker_rejected():
                    return
                self._emit_hud(
                    voice_pb2.HUD_PHASE_IDLE,
                    status_text="Voice filtered (speaker mismatch)",
                )
                return
        user_text = (await asyncio.to_thread(self._recognizer.transcribe_pcm, utt)).strip()
        if not user_text and len(voiced_raw) >= 16000 and voiced_raw != utt:
            user_text = (
                await asyncio.to_thread(self._recognizer.transcribe_pcm, voiced_raw)
            ).strip()
        self._log_event(
            "utterance_finalized",
            pcm_bytes=len(utt),
            chars=len(user_text),
        )
        if user_text:
            self._emit_hud(voice_pb2.HUD_PHASE_THINKING, user_text=user_text)
            if self._on_user_utterance is not None:
                if self._reply_task is not None and not self._reply_task.done():
                    self._reply_task.cancel()
                self._reply_task = asyncio.create_task(self._run_turn(user_text))
        else:
            self._emit_hud(voice_pb2.HUD_PHASE_IDLE)

    async def _utt_idle_loop(self) -> None:
        with contextlib.suppress(asyncio.CancelledError):
            while self._utt_active and not self._playing:
                rem_ms = _UTT_IDLE_FLUSH_MS - (self._now_ms() - self._last_utt_frame_ms)
                if rem_ms <= 0:
                    await self._finalize_utterance()
                    return
                await self._sleep(rem_ms / 1000.0)

    def _reset_barge_probe(self) -> None:
        self._speech_windows = 0
        self._speech_started_ms = None
        self._speech_pcm.clear()
        self._speech_raw_pcm.clear()
        self._low_rms_frames = 0

    def _resume_held_playback(self) -> None:
        was_held = self._held
        self._held = False
        self._reset_barge_probe()
        if was_held and self._emit_fn is not None:
            self._emit_fn(
                voice_pb2.AudioDown(
                    node=self.node,
                    epoch=self.epoch,
                    control=voice_pb2.CONTROL_RESUME,
                )
            )
        self._resume_event.set()

    async def on_audio_up(self, msg: voice_pb2.AudioUp) -> None:
        """Process incoming AudioUp frame, ack pacing, and two-phase barge-in."""
        if msg.ack_down_seq > self.ack_down_seq:
            self.ack_down_seq = msg.ack_down_seq
            self._ack_event.set()

        if not msg.opus_frame:
            return

        raw_pcm = self._opus_decoder.decode(msg.opus_frame)
        pcm = self._denoiser.denoise_frame(raw_pcm) if self._denoiser is not None else raw_pcm
        is_speech = self._vad.is_speech(pcm)
        frame_rms = pcm_rms(pcm)
        self._diag_frames += 1
        if is_speech:
            self._diag_vad_frames += 1
        if frame_rms > self._diag_max_rms:
            self._diag_max_rms = frame_rms
        if self._diag_frames >= 250:
            self._log_event(
                "audio_window",
                frames=self._diag_frames,
                vad_frames=self._diag_vad_frames,
                max_rms=round(self._diag_max_rms, 1),
                noise_rms=round(self._noise_rms, 1),
                utt_active=self._utt_active,
            )
            self._diag_frames = 0
            self._diag_vad_frames = 0
            self._diag_max_rms = 0.0
        now = self._now_ms()

        if not self._playing:
            if self._speech_min_rms <= 0.0:
                near_speech = is_speech
            elif not self._utt_active:
                onset_rms = max((frame_rms, *self._utt_preroll_rms))
                near_speech = is_speech and onset_rms >= max(
                    self._speech_min_rms,
                    self._noise_rms * self._ONSET_SNR,
                )
                if not is_speech:
                    self._noise_rms += self._NOISE_EMA_ALPHA * (frame_rms - self._noise_rms)
            else:
                near_speech = is_speech and (
                    self._noise_rms < self._speech_min_rms
                    or frame_rms >= self._noise_rms * self._SUSTAIN_SNR
                )

            if near_speech:
                if not self._utt_active:
                    self._utt_active = True
                    self._utt_pcm.clear()
                    self._utt_voiced_raw_pcm.clear()
                    self._utt_voiced_pcm.clear()
                    if self._utt_preroll:
                        self._utt_pcm.extend(b"".join(self._utt_preroll))
                        self._utt_preroll.clear()
                        self._utt_preroll_rms.clear()
                    self._log_event(
                        "utterance_started",
                        frame_rms=round(frame_rms, 1),
                        noise_rms=round(self._noise_rms, 1),
                    )
                    self._emit_hud(voice_pb2.HUD_PHASE_LISTENING)
                self._utt_pcm.extend(pcm)
                self._utt_voiced_raw_pcm.extend(raw_pcm)
                self._utt_voiced_pcm.extend(pcm)
                self._utt_speech_bytes = len(self._utt_pcm)
                self._utt_silence_ms = 0.0
                self._turn_checked = False
                self._last_utt_frame_ms = now
                if len(self._utt_pcm) % (SAMPLE_RATE * 2) == 0:
                    self._emit_hud(voice_pb2.HUD_PHASE_LISTENING)
                if self._utt_flush_task is None or self._utt_flush_task.done():
                    self._utt_flush_task = asyncio.create_task(self._utt_idle_loop())
                if len(self._utt_pcm) >= _MAX_UTT_BYTES:
                    await self._finalize_utterance()
            elif self._utt_active:
                if self._speech_min_rms > 0.0 and self._noise_rms >= self._speech_min_rms:
                    capped = min(frame_rms, self._noise_rms * self._SUSTAIN_SNR)
                    self._noise_rms += 0.02 * (capped - self._noise_rms)
                self._utt_pcm.extend(pcm)
                self._utt_silence_ms += 20.0
                self._last_utt_frame_ms = now
                turn_done = False
                if (
                    self._utt_silence_ms >= self._MAX_TURN_SILENCE_MS
                    or len(self._utt_pcm) >= _MAX_UTT_BYTES
                ):
                    turn_done = True
                elif not self._turn_checked and self._utt_silence_ms >= self._MIN_TURN_SILENCE_MS:
                    self._turn_checked = True
                    probe_end = min(
                        len(self._utt_pcm),
                        self._utt_speech_bytes + self._TURN_PROBE_TAIL_BYTES,
                    )
                    turn_done = await asyncio.to_thread(
                        self._turn_detector.is_complete, bytes(self._utt_pcm[:probe_end])
                    )
                if turn_done:
                    await self._finalize_utterance()
            else:
                self._utt_preroll.append(pcm)
                self._utt_preroll_rms.append(frame_rms)
            return

        barge_min_rms = self._barge_in_min_rms
        if self._speech_min_rms > 0.0 and barge_min_rms > 0.0:
            barge_min_rms = max(barge_min_rms, self._noise_rms * self._ONSET_SNR)
        if barge_min_rms <= 0.0 or frame_rms >= barge_min_rms:
            if is_speech:
                self._low_rms_frames = 0
            rms_ok = True
        elif (
            is_speech
            and self._speech_windows > 0
            and self._low_rms_frames < self._MAX_CONSONANT_GAP_FRAMES
        ):
            self._low_rms_frames += 1
            rms_ok = True
        else:
            rms_ok = False
        barge_speech = is_speech and rms_ok

        async def _evaluate_barge_in() -> None:
            if self._verify_speaker is not None:
                if len(self._speech_pcm) < 16000 and len(self._speech_raw_pcm) < 16000:
                    self._resume_held_playback()
                    return
                matched, score = await asyncio.to_thread(
                    self._verify_utterance_candidates,
                    bytes(self._speech_pcm),
                    bytes(self._speech_raw_pcm),
                    bytes(self._speech_pcm),
                )
                self._log_event(
                    "barge_in_speaker_verified",
                    matched=matched,
                    score=round(score, 3),
                    pcm_bytes=len(self._speech_pcm),
                )
                if not matched:
                    self._resume_held_playback()
                    return
            words = (
                await asyncio.to_thread(self._recognizer.transcribe_pcm, bytes(self._speech_pcm))
            ).strip()
            if self._is_echo_or_empty(words):
                self._resume_held_playback()
            else:
                await self._commit_barge_in()

        if barge_speech:
            if self._speech_started_ms is None:
                self._speech_started_ms = now
                if self._barge_preroll:
                    self._speech_pcm.extend(b"".join(self._barge_preroll))
                    self._barge_preroll.clear()
            self._speech_windows += 1
            self._speech_pcm.extend(pcm)
            self._speech_raw_pcm.extend(raw_pcm)

            # Phase 1: 8 VAD speech frames (160 ms) -> CONTROL_HOLD
            if self._speech_windows == 8 and not self._held:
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

            # Phase 2: >= 360 ms (or 18 frames) -> verify speech is not echo/noise before commit
            elapsed_ms = now - self._speech_started_ms
            if (elapsed_ms >= 360.0 or self._speech_windows >= 18) and (
                self._verify_speaker is None
                or len(self._speech_pcm) >= 16000
                or len(self._speech_raw_pcm) >= 16000
            ):
                await _evaluate_barge_in()
        else:
            if self._held:
                await _evaluate_barge_in()
            else:
                self._reset_barge_probe()
                self._barge_preroll.append(pcm)

    async def _run_turn(self, user_text: str) -> None:
        if self._on_user_utterance is None:
            return
        with contextlib.suppress(asyncio.CancelledError):
            await self._on_user_utterance(user_text)

    async def _commit_barge_in(self) -> None:
        played = self.played_text_for_ack()
        self._barge_played_text = played
        self.ack_down_seq = self.sent_seq
        self._current_play_text = ""
        self.epoch += 1
        self._playing = False
        self._cancel_event.set()
        self._held = False
        self._resume_event.set()
        self._ack_event.set()
        if len(self._speech_pcm) > 0:
            self._utt_active = True
            self._utt_pcm = bytearray(self._speech_pcm)
            self._utt_voiced_raw_pcm = bytearray(self._speech_raw_pcm or self._speech_pcm)
            self._utt_voiced_pcm = bytearray(self._speech_pcm)
            self._utt_speech_bytes = len(self._utt_pcm)
            self._utt_silence_ms = 0.0
            self._turn_checked = False
            self._last_utt_frame_ms = self._now_ms()
            if self._utt_flush_task is None or self._utt_flush_task.done():
                self._utt_flush_task = asyncio.create_task(self._utt_idle_loop())
        self._barge_preroll.clear()
        self._utt_preroll.clear()
        self._utt_preroll_rms.clear()
        self._reset_barge_probe()

        if self._emit_fn is not None:
            self._emit_fn(
                voice_pb2.AudioDown(
                    node=self.node,
                    epoch=self.epoch,
                    control=voice_pb2.CONTROL_CLEAR,
                    hud=voice_pb2.HudState(phase=voice_pb2.HUD_PHASE_LISTENING),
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
