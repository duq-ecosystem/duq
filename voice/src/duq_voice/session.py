from __future__ import annotations

import asyncio
import contextlib
import json
import logging
import re
import time
from collections import deque
from collections.abc import Awaitable, Callable
from dataclasses import dataclass

from duq_voice.gen.duq.voice.v1 import voice_pb2
from duq_voice.speech import (
    SAMPLE_RATE,
    OpusFrameDecoder,
    Recognizer,
    Synthesizer,
    TurnDetector,
    VadDetector,
    int_to_en_words,
    int_to_ru_words,
    pcm_rms,
    pcm_to_opus_frames,
    split_clauses,
)
from duq_voice.telemetry import (
    elapsed_ms,
    make_telemetry_event,
    new_traceparent,
    resolve_traceparent,
    unix_ms_now,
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


_GROUPED_DIGITS_RE = re.compile(
    r"\b\d{1,3}(?:(?:[\s\u00a0\u202f]+\d{3})+|(?:,\d{3}){2,}|(?:\.\d{3}){2,})\b"
)
_GROUPED_SEP_RE = re.compile(r"[\s\u00a0\u202f,.]+")
_DECIMAL_RE = re.compile(r"\b(\d+)[.,](\d+)\b")
_QUERY_TOKEN_RE = re.compile(r"\d+[.,]\d+|\w+")
_RU_TEEN_ONSETS = {
    "пятнадцать": "пять",
    "шестнадцать": "шесть",
    "семнадцать": "семь",
}
_NO_PREFIX_EXTEND_TOKENS = frozenset(
    {"сто", "два", "две", "три", "one", "two", "six", "ten", "and"}
)
_BARGE_COMMAND_WORDS = frozenset(
    {
        "стоп",
        "стой",
        "стойте",
        "нет",
        "хватит",
        "подожди",
        "подождите",
        "погоди",
        "отмена",
        "отмени",
        "тихо",
        "тише",
        "замолчи",
        "молчи",
        "выключи",
        "пауза",
        "stop",
        "wait",
        "cancel",
        "quiet",
        "pause",
    }
)
_DIGIT_ORDINAL_STEMS: dict[str, tuple[str, ...]] = {
    "0": ("нулев", "десят", "сот"),
    "1": ("перв",),
    "2": ("втор",),
    "3": ("трет",),
    "4": ("четверт",),
    "5": ("пят",),
    "6": ("шест",),
    "7": ("седьм",),
    "8": ("восьм",),
    "9": ("девят",),
}
_DECIMAL_DENOMINATORS: dict[int, tuple[str, str]] = {
    1: ("десятых", "десятая"),
    2: ("сотых", "сотая"),
    3: ("тысячных", "тысячная"),
}
_MINUS_RE = re.compile(
    r"\u2212|(?<!\w)[-\u2013](?=\d)|(?:^|[=(])\s*[-\u2013]\s*(?=\d)|(?<=\d)\s*[-\u2013]\s*(?=\d)"
)
_REF_MATH_SYMBOLS: tuple[tuple[re.Pattern[str], tuple[str, ...]], ...] = (
    (
        re.compile(r"\u00d7|\u22c5|(?<=\d)\s*\*\s*(?=\d)|(?<=\s)\*(?=\s)"),
        ("умножить", "на", "times", "multiply"),
    ),
    (re.compile(r"\+"), ("плюс", "прибавить", "plus")),
    (
        re.compile(r"="),
        ("равно", "равен", "равна", "равны", "равняется", "будет", "получится", "equals", "equal"),
    ),
    (
        re.compile(r"\u00f7|(?<=\d)\s*/\s*(?=\d)"),
        ("разделить", "делить", "деленное", "на", "divided", "over"),
    ),
    (re.compile(r"%"), ("процент", "percent")),
    (_MINUS_RE, ("минус", "вычесть", "minus")),
)
_QUERY_MATH_SYMBOLS: tuple[tuple[re.Pattern[str], tuple[str, ...]], ...] = (
    (
        re.compile(r"\u00d7|\u22c5|(?<=\d)\s*\*\s*(?=\d)|(?<=\s)\*(?=\s)"),
        ("умножить", "times", "multiply"),
    ),
    (re.compile(r"\+"), ("плюс", "прибавить", "plus")),
    (
        re.compile(r"="),
        ("равно", "равен", "равна", "равны", "равняется", "будет", "получится", "equals", "equal"),
    ),
    (
        re.compile(r"\u00f7|(?<=\d)\s*/\s*(?=\d)"),
        ("разделить", "делить", "деленное", "divided", "over"),
    ),
    (re.compile(r"%"), ("процент", "percent")),
    (_MINUS_RE, ("минус", "вычесть", "minus")),
)


def _coalesce_digit_groups(text: str) -> str:
    return _GROUPED_DIGITS_RE.sub(lambda m: _GROUPED_SEP_RE.sub("", m.group(0)), text)


def _add_number_tokens(tokens: set[str], num_s: str) -> None:
    tokens.add(num_s)
    val = int(num_s)
    tokens.update(int_to_ru_words(val))
    tokens.update(int_to_en_words(val))
    rem100 = val % 100
    if val > 100 and rem100 != 0:
        tokens.add("and")
    rem10 = val % 10
    if rem10 == 1 and rem100 != 11:
        tokens.update(("одна", "одно"))
    elif rem10 == 2 and rem100 != 12:
        tokens.add("две")
    if len(num_s) == 4 and not num_s.startswith("0"):
        hi = int(num_s[:2])
        tokens.update(int_to_ru_words(hi))
        tokens.update(int_to_en_words(hi))
        if num_s[2] == "0" and num_s[3] != "0":
            tokens.update(("ноль", "zero", "oh"))


def _expand_echo_ref_tokens(raw_ref: str) -> set[str]:
    coalesced = _coalesce_digit_groups(raw_ref)
    base_words = _normalize_speech(raw_ref).split()
    tokens: set[str] = set(base_words)
    tokens.update(_normalize_speech(coalesced).split())
    for int_s, frac_s in _DECIMAL_RE.findall(coalesced):
        tokens.add(int_s + frac_s)
        for ch in frac_s:
            _add_number_tokens(tokens, ch)
        if len(frac_s) == 3 and len(int_s) <= 3:
            _add_number_tokens(tokens, int_s + frac_s)
        tokens.update(("целых", "целая", "точка", "запятая", "point"))
        denom = _DECIMAL_DENOMINATORS.get(len(frac_s))
        if denom is not None:
            tokens.update(denom)
    for num_s in re.findall(r"\d+", raw_ref):
        _add_number_tokens(tokens, num_s)
    for num_s in re.findall(r"\d+", coalesced):
        _add_number_tokens(tokens, num_s)
    if any(w.startswith("тысяч") for w in tokens):
        tokens.update(("одна", "один", "тыс"))
    if any(w.startswith("миллион") for w in tokens):
        tokens.update(("один", "млн"))
    if any(w.startswith("миллиард") for w in tokens):
        tokens.update(("один", "млрд"))
    if any(w in ("thousand", "million", "billion") for w in base_words):
        tokens.add("one")
    if any(w.startswith("равн") or w == "равен" for w in tokens):
        tokens.update(("равно", "равен"))
    for tok in tuple(tokens):
        onset = _RU_TEEN_ONSETS.get(tok)
        if onset is not None:
            tokens.add(onset)
    for pattern, synonyms in _REF_MATH_SYMBOLS:
        if pattern.search(raw_ref):
            tokens.update(synonyms)
    return tokens


def _tokens_match(wt: str, at: str) -> bool:
    if wt[:5] == "милли" and at[:5] == "милли":
        return wt[:7] == at[:7] or at.startswith(wt)
    return (
        wt[:5] == at[:5]
        or (len(wt) >= 3 and at.startswith(wt))
        or (len(at) >= 3 and at not in _NO_PREFIX_EXTEND_TOKENS and wt.startswith(at))
    )


def _word_matches_ast(wt: str, ast_tokens: set[str]) -> bool:
    return any(_tokens_match(wt, at) for at in ast_tokens)


def _ru_word_matches_ast(rw: str, ast_tokens: set[str]) -> bool:
    if rw in _NO_PREFIX_EXTEND_TOKENS:
        return rw in ast_tokens or (rw in ("два", "две") and bool({"два", "две"} & ast_tokens))
    if _word_matches_ast(rw, ast_tokens):
        return True
    if rw == "один":
        return "одна" in ast_tokens or "одно" in ast_tokens
    return False


def _query_int_matches_ast(wt: str, ast_tokens: set[str]) -> bool:
    if any(wt == at or (len(wt) >= 2 and wt in at) for at in ast_tokens):
        return True
    val = int(wt)
    return all(_ru_word_matches_ast(rw, ast_tokens) for rw in int_to_ru_words(val)) or all(
        (ew in ast_tokens if ew in _NO_PREFIX_EXTEND_TOKENS else _word_matches_ast(ew, ast_tokens))
        for ew in int_to_en_words(val)
    )


def _query_token_matches_ast(wt: str, ast_tokens: set[str]) -> bool:
    if "." in wt or "," in wt:
        int_s, frac_s = wt.replace(",", ".").split(".")
        if (
            len(frac_s) == 3
            and len(int_s) <= 3
            and _query_int_matches_ast(int_s + frac_s, ast_tokens)
        ):
            return True
        if not _query_int_matches_ast(int_s, ast_tokens):
            return False
        return _query_int_matches_ast(frac_s, ast_tokens) or all(
            _query_int_matches_ast(ch, ast_tokens) for ch in frac_s
        )
    if wt.isdigit():
        return _query_int_matches_ast(wt, ast_tokens)
    return _word_matches_ast(wt, ast_tokens)


def _barge_inflected_or_ordinal_matches(
    clean: str, ast_tokens: set[str], ref_digits: set[str]
) -> bool:
    if clean in _BARGE_COMMAND_WORDS or clean.isdigit():
        return False
    for digit in ref_digits:
        for stem in _DIGIT_ORDINAL_STEMS.get(digit, ()):
            if clean.startswith(stem) and len(clean) <= len(stem) + 4:
                return True
    if len(clean) < 4 or clean[:3] in _NO_PREFIX_EXTEND_TOKENS:
        return False
    if len(clean) <= 6 and any(
        4 <= len(rw) <= 6
        and abs(len(clean) - len(rw)) <= 1
        and (
            clean[: min(len(clean), len(rw)) - 1] == rw[: min(len(clean), len(rw)) - 1]
            or (max(len(clean), len(rw)) <= 5 and clean[:2] == rw[:2] and clean[-2:] == rw[-2:])
        )
        for rw in ast_tokens
    ):
        return True
    if len(clean) >= 7:
        tail = clean[3:].lstrip("\u043e\u0435")
        return (
            len(tail) >= 3
            and any(len(rw) >= 4 and clean[:3] == rw[:3] for rw in ast_tokens)
            and _word_matches_ast(tail, ast_tokens)
        )
    return False


@dataclass
class _ClauseSpan:
    text: str
    start_seq: int
    end_seq: int


class BareVoiceSession:
    """Full-duplex voice session with 20 ms Opus pacing and two-phase cough-safe barge-in."""

    _MIN_TURN_SILENCE_MS: float = 700.0
    _TURN_PROBE_TAIL_BYTES: int = 5 * 640
    _MAX_TURN_SILENCE_MS: float = 1600.0
    _BARGE_PREROLL_FRAMES: int = 5
    _PREBUFFER_FRAMES: int = 8
    _MAX_CONSONANT_GAP_FRAMES: int = 4
    _UTT_PREROLL_FRAMES: int = 25
    _BARGE_ECHO_CHECK_MAX_SCORE: float = 0.42
    _BARGE_ECHO_RETENTION_BYTES: int = 48000
    _BARGE_LOW_SCORE_ASR_THRESHOLD: float = 0.35
    _BARGE_LOW_SCORE_MIN_PCM_BYTES: int = 22400
    _POST_PLAY_ECHO_GUARD_MS: float = 1800.0
    _POST_ACK_ECHO_GUARD_MS: float = 1500.0
    _ECHO_GUARD_MAX_SCORE: float = 0.42

    def __init__(
        self,
        *,
        node: str,
        recognizer: Recognizer,
        synthesizer: Synthesizer,
        vad: VadDetector,
        turn_detector: TurnDetector,
        verify_speaker: Callable[[bytes], tuple[bool, float]] | None = None,
        verify_barge_speaker: Callable[[bytes], tuple[bool, float]] | None = None,
        is_call_confirmed: Callable[[], bool] | None = None,
        on_speaker_rejected: Callable[[], bool] | None = None,
        on_utterance_pcm: Callable[[bytes], None] | None = None,
        on_user_utterance: Callable[[str], Awaitable[None]] | None = None,
        on_user_turn: Callable[[str, str, list[voice_pb2.TelemetryEvent]], Awaitable[None]]
        | None = None,
        on_barge_in_cancel: Callable[[str], Awaitable[None]] | None = None,
        emit_fn: Callable[[voice_pb2.AudioDown], None] | None = None,
        emit_telemetry: Callable[[voice_pb2.TelemetryEvent], None] | None = None,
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
        self._verify_speaker = verify_speaker
        self._verify_barge_speaker = (
            verify_speaker if verify_barge_speaker is None else verify_barge_speaker
        )
        self._is_call_confirmed = is_call_confirmed
        self._on_speaker_rejected = on_speaker_rejected
        self._on_utterance_pcm = on_utterance_pcm
        self._on_user_utterance = on_user_utterance
        self._on_user_turn = on_user_turn
        self._on_barge_in_cancel = on_barge_in_cancel
        self._sleep = sleep_fn
        self._now_ms = now_ms_fn

        self._playing = False
        self._thinking = False
        self._emit_fn: Callable[[voice_pb2.AudioDown], None] | None = emit_fn
        self._emit_telemetry: Callable[[voice_pb2.TelemetryEvent], None] | None = emit_telemetry
        self._turn_id: str = ""
        self._traceparent: str = ""
        self._pending_telemetry: deque[voice_pb2.TelemetryEvent] = deque(maxlen=64)
        self._clause_spans: list[_ClauseSpan] = []
        self._current_play_text: str = ""
        self._last_play_text: str = ""
        self._echo_guard_until_ms: float = 0.0
        self._barge_played_text: str | None = None

        self._ack_event = asyncio.Event()
        self._cancel_event = asyncio.Event()

        # Rolling double-talk barge-in state (20 ms frames, capped at 2.0 s)
        self._speech_windows: int = 0
        self._barge_silence_frames: int = 0
        self._last_barge_probe_windows: int = 0
        self._barge_echo_trimmed: bool = False
        self._barge_pending_since_windows: int = 0
        self._speech_pcm = bytearray()
        self._barge_preroll: deque[bytes] = deque(maxlen=self._BARGE_PREROLL_FRAMES)
        self._low_rms_frames: int = 0
        self._barge_in_min_rms = barge_in_min_rms
        self._speech_min_rms = speech_min_rms
        self._owner_rms_ema: float = 0.0
        self._diag_frames: int = 0
        self._diag_vad_frames: int = 0
        self._diag_max_rms: float = 0.0

        # User utterance collection state when not playing
        self._opus_decoder = OpusFrameDecoder()
        self._utt_active = False
        self._utt_barge_verified = False
        self._utt_verify_score: float = 1.0
        self._utt_echo_text: str = ""
        self._utt_onset_offset: int = 0
        self._utt_pcm = bytearray()
        self._utt_preroll: deque[bytes] = deque(maxlen=self._UTT_PREROLL_FRAMES)
        self._utt_ema_rms: float = 0.0
        self._utt_peak_rms: float = 0.0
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

    @property
    def turn_id(self) -> str:
        return self._turn_id

    @property
    def traceparent(self) -> str:
        return self._traceparent

    def bind_turn(self, turn_id: str, traceparent: str = "") -> str:
        """Bind active turn_id and W3C traceparent for logs and emitted telemetry events."""
        self._turn_id = turn_id
        self._traceparent = resolve_traceparent(traceparent)
        return self._traceparent

    def drain_telemetry_events(self) -> list[voice_pb2.TelemetryEvent]:
        """Pop buffered TelemetryEvent records in emission order."""
        events = list(self._pending_telemetry)
        self._pending_telemetry.clear()
        return events

    def _clear_telemetry_turn(self) -> None:
        self._turn_id = ""
        self._traceparent = ""
        self._pending_telemetry.clear()

    def cancel_playback(self) -> None:
        """Signal any active play_text call to stop immediately."""
        self._cancel_event.set()
        self._ack_event.set()

    def hang_up(self) -> None:
        """Immediately abort active playback, reply task, and utterance capture on user hang-up."""
        self.ack_down_seq = self.sent_seq
        self._current_play_text = ""
        self._last_play_text = ""
        self._echo_guard_until_ms = 0.0
        self._barge_played_text = None
        self.epoch += 1
        self.last_interrupted = True
        self._playing = False
        self._thinking = False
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
        self._utt_barge_verified = False
        self._utt_verify_score = 1.0
        self._utt_echo_text = ""
        self._utt_onset_offset = 0
        self._thinking = False
        self._utt_pcm.clear()
        self._utt_ema_rms = 0.0
        self._utt_peak_rms = 0.0
        self._utt_speech_bytes = 0
        self._utt_silence_ms = 0.0
        self._turn_checked = False
        self._clear_telemetry_turn()
        self._reset_barge_probe()
        self._barge_preroll.clear()
        self._utt_preroll.clear()
        self._opus_decoder.reset()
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
        self._utt_active = False
        self._utt_barge_verified = False
        self._utt_verify_score = 1.0
        self._utt_echo_text = ""
        self._utt_onset_offset = 0
        self._utt_pcm.clear()
        self._utt_preroll.clear()
        self._utt_ema_rms = 0.0
        self._utt_peak_rms = 0.0
        self._utt_speech_bytes = 0
        self._utt_silence_ms = 0.0
        self._turn_checked = False
        self._thinking = False
        self._reset_barge_probe()
        self._barge_preroll.clear()
        self._playing = True
        self._emit_fn = emit
        self._cancel_event.clear()
        self._clause_spans = []
        self._current_play_text = text
        self._last_play_text = ""
        self._echo_guard_until_ms = 0.0
        play_epoch = self.epoch

        next_task: asyncio.Task[list[bytes]] | None = None
        self.ack_down_seq = self.sent_seq
        seq_cursor = self.sent_seq
        credit_frames = max(1, int((self.rtt_ms + self.rtt_margin_ms) // 20))
        prebuffer = min(self._PREBUFFER_FRAMES, credit_frames)
        emitted_in_play = 0
        paced_frames = 0
        pace_origin_ms: float | None = None
        play_start_ns = time.monotonic_ns()
        ttfa_recorded = False
        ttfa_event: voice_pb2.TelemetryEvent | None = None
        cancelled_exc = False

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
                    if not ttfa_recorded:
                        ttfa_recorded = True
                        ttfa_ms = elapsed_ms(play_start_ns)
                        ttfa_event = self._record_stage(
                            "tts_ttfa_ms", duration_ms=ttfa_ms, ok=True, chars=len(text)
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
        except asyncio.CancelledError:
            cancelled_exc = True
            self.last_interrupted = True
            raise
        finally:
            if next_task is not None and not next_task.done():
                next_task.cancel()
                with contextlib.suppress(asyncio.CancelledError):
                    await next_task
            if self.epoch == play_epoch:
                if not self.last_interrupted and not self._cancel_event.is_set():
                    unacked_ms = (self.sent_seq - self.ack_down_seq) * 20.0
                    self._last_play_text = self._emitted_play_text()
                    self._echo_guard_until_ms = (
                        self._now_ms() + unacked_ms + self._POST_PLAY_ECHO_GUARD_MS
                    )
                    self._utt_preroll.clear()
                self._playing = False
                self._current_play_text = ""
            if cancelled_exc:
                if ttfa_event is not None:
                    with contextlib.suppress(ValueError):
                        self._pending_telemetry.remove(ttfa_event)
                total_ms = elapsed_ms(play_start_ns)
                if not ttfa_recorded:
                    self._record_stage(
                        "tts_ttfa_ms",
                        duration_ms=total_ms,
                        ok=False,
                        buffer=False,
                        chars=len(text),
                    )
                played_cancel = self.played_text_for_ack()
                self._record_stage(
                    "playback_interrupted",
                    duration_ms=total_ms,
                    ok=False,
                    buffer=False,
                    interrupted=True,
                    chars=len(played_cancel),
                )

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
        total_ms = elapsed_ms(play_start_ns)
        if not ttfa_recorded:
            self._record_stage("tts_ttfa_ms", duration_ms=total_ms, ok=False, chars=len(text))
        interrupted = (
            self.last_interrupted or self._cancel_event.is_set() or self.epoch != play_epoch
        )
        if interrupted:
            self.last_interrupted = True
        ev_name = "playback_interrupted" if interrupted else "playback_finished"
        self._record_stage(
            ev_name,
            duration_ms=total_ms,
            ok=not interrupted,
            interrupted=interrupted,
            chars=len(played),
        )
        if self._utt_active:
            self._turn_id = ""
            self._traceparent = new_traceparent()
        return played

    def _emitted_play_text(self) -> str:
        if self._clause_spans:
            return " ".join(s.text for s in self._clause_spans)
        return self._current_play_text

    def _is_echo_or_empty(self, words: str, ref_text: str | None = None) -> bool:
        raw_words = words.lower().replace("\u0451", "\u0435")
        coalesced_words = _coalesce_digit_groups(raw_words)
        query_symbols = [
            synonyms for pattern, synonyms in _QUERY_MATH_SYMBOLS if pattern.search(coalesced_words)
        ]
        norm_words = _normalize_speech(raw_words)
        if (len(norm_words) < 2 and not query_symbols) or norm_words in _BREATH_FILLERS:
            return True
        raw_ref = (
            (self._emitted_play_text() if ref_text is None else ref_text)
            .lower()
            .replace("\u0451", "\u0435")
        )
        norm_ast = _normalize_speech(raw_ref)
        if not query_symbols and norm_words in norm_ast:
            return True
        ast_tokens = _expand_echo_ref_tokens(raw_ref)
        if not ast_tokens:
            return False
        if not all(
            any(_word_matches_ast(syn, ast_tokens) for syn in synonyms)
            for synonyms in query_symbols
        ):
            return False
        word_tokens = [
            w for w in _QUERY_TOKEN_RE.findall(coalesced_words) if len(w) >= 2 or w.isdigit()
        ]
        return bool(word_tokens or query_symbols) and all(
            _query_token_matches_ast(wt, ast_tokens) for wt in word_tokens
        )

    def _is_barge_echo_window(self, words: str, score: float) -> bool:
        if self._is_echo_or_empty(words):
            self._barge_pending_since_windows = 0
            return True
        raw_ref = self._emitted_play_text().lower().replace("\u0451", "\u0435")
        ast_tokens = _expand_echo_ref_tokens(raw_ref)
        if not ast_tokens:
            self._barge_pending_since_windows = 0
            return False
        ref_digits = {ch for ch in raw_ref if ch.isdigit()}
        in_echo_band = 0.0 < score < self._BARGE_ECHO_CHECK_MAX_SCORE
        in_low_band = 0.0 < score < self._BARGE_LOW_SCORE_ASR_THRESHOLD

        def span_is_echo(sub_toks: list[str]) -> bool:
            if not sub_toks:
                return False
            joined = " ".join(sub_toks)
            if self._is_echo_or_empty(joined, raw_ref):
                return True
            sub_coal = _coalesce_digit_groups(joined)
            q_toks = [w for w in _QUERY_TOKEN_RE.findall(sub_coal) if len(w) >= 2 or w.isdigit()]
            miss_indices = [
                idx
                for idx, wt in enumerate(q_toks)
                if not (
                    _query_token_matches_ast(wt, ast_tokens)
                    or _barge_inflected_or_ordinal_matches(wt, ast_tokens, ref_digits)
                )
            ]
            if not miss_indices:
                return True
            if miss_indices[-1] == len(q_toks) - 1 or any(
                q_toks[i] in _BARGE_COMMAND_WORDS or q_toks[i].isdigit() for i in miss_indices
            ):
                return False
            if in_echo_band and len(miss_indices) == 1 and len(q_toks) >= 3:
                return True
            return (
                in_low_band
                and len(q_toks) >= 5
                and len(miss_indices) == 2
                and miss_indices[1] > miss_indices[0] + 1
            )

        raw_words = words.lower().replace("\u0451", "\u0435")
        coalesced_words = _coalesce_digit_groups(raw_words)
        full_syms = [syns for pat, syns in _QUERY_MATH_SYMBOLS if pat.search(coalesced_words)]
        if not all(any(_word_matches_ast(syn, ast_tokens) for syn in syns) for syns in full_syms):
            self._barge_pending_since_windows = 0
            return False
        toks = [w for w in _QUERY_TOKEN_RE.findall(raw_words) if len(w) >= 2 or w.isdigit()]
        if span_is_echo(toks):
            self._barge_pending_since_windows = 0
            return True
        if (
            self._barge_echo_trimmed
            and len(toks) >= 2
            and toks[0] not in _BARGE_COMMAND_WORDS
            and span_is_echo(toks[1:])
        ):
            self._barge_pending_since_windows = 0
            return True
        if (
            in_echo_band
            and self._barge_silence_frames < 3
            and toks
            and toks[-1] not in _BARGE_COMMAND_WORDS
            and (
                not toks[-1].isdigit()
                or (len(toks) >= 2 and toks[-2].isdigit() and toks[-1][0] in ref_digits)
                or any(_ru_word_matches_ast(w, ast_tokens) for w in int_to_ru_words(int(toks[-1])))
            )
        ):
            eff = (
                toks[1:]
                if (
                    self._barge_echo_trimmed
                    and len(toks) >= 3
                    and toks[0] not in _BARGE_COMMAND_WORDS
                    and span_is_echo(toks[1:2])
                )
                else toks
            )
            if len(eff) >= 3 and span_is_echo(eff[:-1]):
                self._barge_pending_since_windows = max(1, self._speech_windows)
                return True
            if (
                in_low_band
                and not any(t in _BARGE_COMMAND_WORDS for t in eff)
                and (
                    (2 <= len(eff) <= 3 and span_is_echo(eff[:1]))
                    or (len(eff) == 2 and len(eff[0]) <= 3 and span_is_echo(eff[1:]))
                    or (len(eff) == 1 and self._barge_echo_trimmed)
                )
            ):
                if self._barge_pending_since_windows == 0:
                    self._barge_pending_since_windows = max(1, self._speech_windows)
                    return True
                if self._speech_windows - self._barge_pending_since_windows < 16:
                    return True
        self._barge_pending_since_windows = 0
        return False

    def _strip_leading_echo_prefix(self, words: str, ref_text: str) -> str:
        if not ref_text:
            return words
        rest = words.strip()
        while True:
            match = re.match(r"^([^.!?]+[.!?]+)\s+(.+)$", rest)
            if match is None or not self._is_echo_or_empty(match.group(1), ref_text):
                return rest
            rest = match.group(2).strip()

    def _log_event(self, event: str, **fields: object) -> None:
        if _LOG.isEnabledFor(logging.INFO):
            payload: dict[str, object] = {
                "event": event,
                "node": self.node,
                "unix_ms": unix_ms_now(),
            }
            if self._turn_id:
                payload["turn_id"] = self._turn_id
            if self._traceparent:
                payload["traceparent"] = self._traceparent
            payload.update(fields)
            _LOG.info(json.dumps(payload))

    def _emit_stage(
        self,
        name: str,
        *,
        duration_ms: int = 0,
        ok: bool = True,
        buffer: bool = True,
        **attrs: object,
    ) -> voice_pb2.TelemetryEvent | None:
        try:
            event = make_telemetry_event(
                name,
                duration_ms=duration_ms,
                ok=ok,
                unix_ms=unix_ms_now(),
                **attrs,
            )
            if buffer:
                self._pending_telemetry.append(event)
            if self._emit_telemetry is not None:
                self._emit_telemetry(event)
            return event
        except Exception:
            _LOG.debug("telemetry emit failed for %s", name, exc_info=True)
            return None

    def _record_stage(
        self,
        name: str,
        *,
        duration_ms: int = 0,
        ok: bool = True,
        buffer: bool = True,
        **attrs: object,
    ) -> voice_pb2.TelemetryEvent | None:
        self._log_event(name, duration_ms=duration_ms, ok=ok, **attrs)
        return self._emit_stage(
            name,
            duration_ms=duration_ms,
            ok=ok,
            buffer=buffer,
            **attrs,
        )

    async def _check_utterance_speaker(
        self,
        utt: bytes,
        verify_utt: bytes,
        speech_end: int,
        unconfirmed_wake: bool,
        echo_guarded: bool = False,
    ) -> tuple[bool, bool, float]:
        if self._verify_speaker is None:
            return True, False, 1.0
        verify_start_ns = time.monotonic_ns()
        if len(verify_utt) >= 16000:
            probe = verify_utt
        elif unconfirmed_wake or echo_guarded:
            probe = (
                verify_utt if len(verify_utt) >= 9600 or not unconfirmed_wake else utt[:speech_end]
            )
        else:
            return True, False, 0.0
        pcm_len = len(probe)
        verify_ok = False
        matched, score = False, 0.0
        try:
            if pcm_len >= 9600:
                matched, score = await asyncio.to_thread(self._verify_speaker, probe)
            verify_ok = True
        finally:
            self._record_stage(
                "speaker_verified",
                duration_ms=elapsed_ms(verify_start_ns),
                ok=verify_ok,
                matched=bool(matched),
                score=round(score, 3),
                pcm_bytes=pcm_len,
            )
        return matched, matched, score

    async def _finalize_utterance(self) -> None:
        self._cancel_utt_flush()
        if not self._utt_active:
            return
        was_barge_verified = self._utt_barge_verified
        verify_score = self._utt_verify_score
        utt_echo_text = self._utt_echo_text
        echo_guarded = bool(utt_echo_text)
        unconfirmed_wake = self._is_call_confirmed is not None and not self._is_call_confirmed()
        utt_peak_rms = self._utt_peak_rms
        utt = bytes(self._utt_pcm)
        speech_end = (
            min(len(utt), self._utt_speech_bytes) if self._utt_speech_bytes > 0 else len(utt)
        )
        onset_offset = min(self._utt_onset_offset, speech_end)
        fg_start = onset_offset
        if self._speech_min_rms > 0.0 and utt_peak_rms > 0.0:
            fg_floor = max(self._speech_min_rms, 0.35 * utt_peak_rms)
            for off in range(onset_offset, speech_end - 639, 640):
                if pcm_rms(utt[off : off + 640]) >= fg_floor:
                    fg_start = off
                    break
        stt_start = max(0, fg_start - self._UTT_PREROLL_FRAMES * 640)
        verify_utt = (
            utt[fg_start:speech_end]
            if speech_end - fg_start >= 16000
            else utt[onset_offset:speech_end]
        )
        stt_utt = utt[stt_start : min(len(utt), speech_end + 10 * 640)]
        self._utt_active = False
        self._utt_barge_verified = False
        self._utt_verify_score = 1.0
        self._utt_echo_text = ""
        self._utt_onset_offset = 0
        self._utt_pcm.clear()
        self._utt_ema_rms = 0.0
        self._utt_peak_rms = 0.0
        self._utt_speech_bytes = 0
        self._utt_silence_ms = 0.0
        if self._on_utterance_pcm is not None and len(verify_utt) >= 16000:
            self._on_utterance_pcm(verify_utt)
        if not was_barge_verified:
            allowed, verified_owner, verify_score = await self._check_utterance_speaker(
                utt, verify_utt, speech_end, unconfirmed_wake, echo_guarded
            )
            if not allowed:
                self._clear_telemetry_turn()
                if self._thinking:
                    return
                if self._on_speaker_rejected is not None and self._on_speaker_rejected():
                    return
                if echo_guarded:
                    self._emit_hud(voice_pb2.HUD_PHASE_IDLE)
                    return
                self._emit_hud(
                    voice_pb2.HUD_PHASE_IDLE,
                    status_text="Voice filtered (speaker mismatch)",
                )
                return
            if verified_owner and utt_peak_rms > 0.0:
                self._owner_rms_ema = (
                    0.7 * self._owner_rms_ema + 0.3 * utt_peak_rms
                    if self._owner_rms_ema > 0.0
                    else utt_peak_rms
                )
        stt_start_ns = time.monotonic_ns()
        stt_ok = False
        user_text = ""
        try:
            user_text = (await asyncio.to_thread(self._recognizer.transcribe_pcm, stt_utt)).strip()
            if echo_guarded:
                if (
                    self._verify_speaker is None or verify_score < self._ECHO_GUARD_MAX_SCORE
                ) and self._is_echo_or_empty(user_text, utt_echo_text):
                    user_text = ""
                else:
                    user_text = self._strip_leading_echo_prefix(user_text, utt_echo_text)
            norm_user = _normalize_speech(user_text)
            if len(norm_user) < 2 or norm_user in _BREATH_FILLERS:
                user_text = ""
            stt_ok = True
        finally:
            self._record_stage(
                "stt_ms",
                duration_ms=elapsed_ms(stt_start_ns),
                ok=stt_ok,
                pcm_bytes=len(stt_utt),
                chars=len(user_text),
            )
        self._log_event(
            "utterance_finalized",
            pcm_bytes=len(stt_utt),
            chars=len(user_text),
        )
        if user_text:
            self._emit_hud(voice_pb2.HUD_PHASE_THINKING, user_text=user_text)
            if self._on_user_turn is not None or self._on_user_utterance is not None:
                self._thinking = True
                snap_tp = resolve_traceparent(self._traceparent)
                snap_events = self.drain_telemetry_events()
                if self._reply_task is not None and not self._reply_task.done():
                    self._reply_task.cancel()
                self._reply_task = asyncio.create_task(
                    self._run_turn(user_text, snap_tp, snap_events)
                )
        else:
            self._clear_telemetry_turn()
            if not self._thinking:
                if (
                    unconfirmed_wake
                    and self._on_speaker_rejected is not None
                    and self._on_speaker_rejected()
                ):
                    return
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
        self._speech_pcm.clear()
        self._low_rms_frames = 0
        self._barge_silence_frames = 0
        self._last_barge_probe_windows = 0
        self._barge_echo_trimmed = False
        self._barge_pending_since_windows = 0

    def clear_thinking(self) -> None:
        """Clear post-utterance thinking phase protection."""
        self._thinking = False

    def _barge_frame_speech(self, is_speech: bool, frame_rms: float) -> bool:
        if self._barge_in_min_rms <= 0.0:
            barge_min_rms = 0.0
        elif self._speech_windows == 0:
            barge_min_rms = max(
                self._barge_in_min_rms,
                min(1150.0, 0.12 * self._owner_rms_ema),
            )
        else:
            barge_min_rms = self._barge_in_min_rms
        if barge_min_rms <= 0.0 or frame_rms >= barge_min_rms:
            if is_speech:
                self._low_rms_frames = 0
            return is_speech
        if (
            is_speech
            and self._speech_windows > 0
            and self._low_rms_frames < self._MAX_CONSONANT_GAP_FRAMES
        ):
            self._low_rms_frames += 1
            return True
        return False

    async def _evaluate_barge_in(self) -> None:
        pcm_snap = bytes(self._speech_pcm)
        barge_verifier = self._verify_barge_speaker
        if barge_verifier is not None:
            if len(pcm_snap) < 12800:
                return
            verify_start_ns = time.monotonic_ns()
            verify_ok = False
            matched, score = False, 0.0
            try:
                matched, score = await asyncio.to_thread(barge_verifier, pcm_snap)
                verify_ok = True
            finally:
                self._record_stage(
                    "barge_in_speaker_verified",
                    duration_ms=elapsed_ms(verify_start_ns),
                    ok=verify_ok,
                    matched=bool(matched),
                    score=round(score, 3),
                    pcm_bytes=len(pcm_snap),
                )
            if not matched:
                if score < 0.08 and len(self._speech_pcm) > 7680:
                    del self._speech_pcm[:-7680]
                return
            if (
                0.0 < score < self._BARGE_LOW_SCORE_ASR_THRESHOLD
                and len(pcm_snap) < self._BARGE_LOW_SCORE_MIN_PCM_BYTES
                and self._barge_silence_frames < 3
            ):
                return
            if score < self._BARGE_ECHO_CHECK_MAX_SCORE:
                words = (await asyncio.to_thread(self._recognizer.transcribe_pcm, pcm_snap)).strip()
                if self._is_barge_echo_window(words, score):
                    if len(self._speech_pcm) > self._BARGE_ECHO_RETENTION_BYTES:
                        del self._speech_pcm[: -self._BARGE_ECHO_RETENTION_BYTES]
                        self._barge_echo_trimmed = True
                    return
            await self._commit_barge_in(score)
            return
        words = (await asyncio.to_thread(self._recognizer.transcribe_pcm, pcm_snap)).strip()
        if not self._is_barge_echo_window(words, 0.0):
            await self._commit_barge_in(0.0)

    async def on_audio_up(self, msg: voice_pb2.AudioUp) -> None:
        """Process incoming AudioUp frame, ack pacing, and rolling double-talk barge-in."""
        if msg.ack_down_seq > self.ack_down_seq:
            self.ack_down_seq = msg.ack_down_seq
            self._ack_event.set()
            if (
                not self._playing
                and self.ack_down_seq >= self.sent_seq
                and self._echo_guard_until_ms > 0.0
            ):
                self._echo_guard_until_ms = min(
                    self._echo_guard_until_ms,
                    self._now_ms() + self._POST_ACK_ECHO_GUARD_MS,
                )

        if not msg.opus_frame:
            return

        pcm = self._opus_decoder.decode(msg.opus_frame)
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
                utt_active=self._utt_active,
            )
            self._diag_frames = 0
            self._diag_vad_frames = 0
            self._diag_max_rms = 0.0
        now = self._now_ms()

        if not self._playing:
            if not self._utt_active:
                if is_speech and (self._speech_min_rms <= 0.0 or frame_rms >= self._speech_min_rms):
                    self._utt_active = True
                    self._utt_barge_verified = False
                    self._utt_verify_score = 1.0
                    self._utt_echo_text = (
                        self._last_play_text if now < self._echo_guard_until_ms else ""
                    )
                    self._utt_pcm.clear()
                    if self._utt_preroll:
                        self._utt_pcm.extend(b"".join(self._utt_preroll))
                        self._utt_preroll.clear()
                    self._utt_onset_offset = len(self._utt_pcm)
                    self._utt_ema_rms = frame_rms
                    self._utt_peak_rms = frame_rms
                    self._utt_pcm.extend(pcm)
                    self._utt_speech_bytes = len(self._utt_pcm)
                    self._utt_silence_ms = 0.0
                    self._turn_checked = False
                    self._last_utt_frame_ms = now
                    self._turn_id = ""
                    self._traceparent = new_traceparent()
                    self._record_stage("utterance_started", frame_rms=round(frame_rms, 1))
                    if not self._thinking:
                        self._emit_hud(voice_pb2.HUD_PHASE_LISTENING)
                    if self._utt_flush_task is None or self._utt_flush_task.done():
                        self._utt_flush_task = asyncio.create_task(self._utt_idle_loop())
                else:
                    self._utt_preroll.append(pcm)
                return

            self._utt_pcm.extend(pcm)
            fg_floor = max(self._speech_min_rms, 0.25 * self._utt_peak_rms)
            is_fg_speech = is_speech and (self._speech_min_rms <= 0.0 or frame_rms >= fg_floor)
            if is_fg_speech:
                self._utt_ema_rms = 0.75 * self._utt_ema_rms + 0.25 * frame_rms
                if self._utt_ema_rms > self._utt_peak_rms:
                    self._utt_peak_rms = self._utt_ema_rms
                self._utt_speech_bytes = len(self._utt_pcm)
                self._utt_silence_ms = 0.0
                self._turn_checked = False
                self._last_utt_frame_ms = now
                if not self._thinking and len(self._utt_pcm) % (SAMPLE_RATE * 2) == 0:
                    self._emit_hud(voice_pb2.HUD_PHASE_LISTENING)
                if self._utt_flush_task is None or self._utt_flush_task.done():
                    self._utt_flush_task = asyncio.create_task(self._utt_idle_loop())
                if len(self._utt_pcm) >= _MAX_UTT_BYTES:
                    await self._finalize_utterance()
            else:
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
                    turn_start_ns = time.monotonic_ns()
                    turn_done = await asyncio.to_thread(
                        self._turn_detector.is_complete, bytes(self._utt_pcm[:probe_end])
                    )
                    raw_prob = getattr(self._turn_detector, "last_prob", None)
                    prob = (
                        round(float(raw_prob), 3)
                        if isinstance(raw_prob, (int, float)) and not isinstance(raw_prob, bool)
                        else (1.0 if turn_done else 0.0)
                    )
                    self._record_stage(
                        "smart_turn",
                        duration_ms=elapsed_ms(turn_start_ns),
                        ok=True,
                        prob=prob,
                        complete=turn_done,
                    )
                if turn_done:
                    await self._finalize_utterance()
            return

        barge_speech = self._barge_frame_speech(is_speech, frame_rms)
        min_probe_windows = 20 if self._verify_barge_speaker is not None else 18

        if barge_speech:
            self._barge_silence_frames = 0
            self._speech_windows += 1
            self._speech_pcm.extend(pcm)
            if len(self._speech_pcm) > 64000:
                del self._speech_pcm[:-64000]
            if self._speech_windows == min_probe_windows or (
                self._speech_windows > min_probe_windows
                and (self._speech_windows - self._last_barge_probe_windows) >= 8
            ):
                self._last_barge_probe_windows = self._speech_windows
                await self._evaluate_barge_in()
        elif self._speech_windows > 0:
            self._barge_silence_frames += 1
            if self._barge_silence_frames <= 3:
                self._speech_pcm.extend(pcm)
                if len(self._speech_pcm) > 64000:
                    del self._speech_pcm[:-64000]
            if (
                self._barge_silence_frames == 3
                and self._speech_windows >= min_probe_windows
                and (
                    self._speech_windows > self._last_barge_probe_windows
                    or len(self._speech_pcm) < self._BARGE_LOW_SCORE_MIN_PCM_BYTES
                    or self._barge_pending_since_windows > 0
                )
            ):
                self._last_barge_probe_windows = self._speech_windows
                await self._evaluate_barge_in()
            elif self._barge_silence_frames >= 15:
                self._reset_barge_probe()
                self._barge_preroll.clear()
        else:
            self._barge_preroll.append(pcm)

    async def _run_turn(
        self,
        user_text: str,
        traceparent: str,
        events: list[voice_pb2.TelemetryEvent],
    ) -> None:
        with contextlib.suppress(asyncio.CancelledError):
            if self._on_user_turn is not None:
                await self._on_user_turn(user_text, traceparent, events)
            elif self._on_user_utterance is not None:
                await self._on_user_utterance(user_text)

    async def _commit_barge_in(self, verify_score: float = 1.0) -> None:
        played = self.played_text_for_ack()
        emitted_text = self._emitted_play_text()
        self._barge_played_text = played
        self.ack_down_seq = self.sent_seq
        self._current_play_text = ""
        self._last_play_text = ""
        self._echo_guard_until_ms = 0.0
        self.epoch += 1
        self._playing = False
        self._thinking = False
        self._cancel_event.set()
        self._ack_event.set()
        if len(self._speech_pcm) > 0:
            seed_rms = pcm_rms(bytes(self._speech_pcm))
            seed_bytes = b"".join(self._barge_preroll) + bytes(self._speech_pcm)
            self._utt_active = True
            self._utt_barge_verified = True
            self._utt_verify_score = verify_score
            self._utt_echo_text = emitted_text
            self._utt_onset_offset = 0
            self._utt_pcm = bytearray(seed_bytes)
            self._utt_ema_rms = seed_rms
            self._utt_peak_rms = seed_rms
            self._utt_speech_bytes = len(self._utt_pcm)
            self._utt_silence_ms = 0.0
            self._turn_checked = False
            self._last_utt_frame_ms = self._now_ms()
            if self._utt_flush_task is None or self._utt_flush_task.done():
                self._utt_flush_task = asyncio.create_task(self._utt_idle_loop())
        self._barge_preroll.clear()
        self._utt_preroll.clear()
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
        if self._turn_id:
            self._record_stage("barge_in_committed", ok=True, turn_id=self._turn_id)
        else:
            self._record_stage("barge_in_committed", ok=True)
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
