from __future__ import annotations

import asyncio
from dataclasses import dataclass, field


class FakeClock:
    """Deterministic virtual clock for async tests (zero time.sleep)."""

    def __init__(self) -> None:
        self._now_ms: float = 0.0
        self._waiters: list[tuple[float, asyncio.Future[None]]] = []

    def now_ms(self) -> float:
        return self._now_ms

    async def sleep(self, seconds: float) -> None:
        target = self._now_ms + seconds * 1000.0
        if target <= self._now_ms:
            return
        loop = asyncio.get_running_loop()
        fut: asyncio.Future[None] = loop.create_future()
        self._waiters.append((target, fut))
        await fut

    async def advance(self, ms: float) -> None:
        self._now_ms += ms
        ready = [item for item in self._waiters if item[0] <= self._now_ms]
        self._waiters = [item for item in self._waiters if item[0] > self._now_ms]
        for _, fut in sorted(ready, key=lambda x: x[0]):
            if not fut.done():
                fut.set_result(None)
        await asyncio.sleep(0)


@dataclass
class FakeRecognizer:
    """In-memory Recognizer double."""

    responses: list[str] = field(default_factory=list)
    default_text: str = ""
    calls: list[bytes] = field(default_factory=list)

    def transcribe_pcm(self, pcm: bytes) -> str:
        self.calls.append(pcm)
        if self.responses:
            return self.responses.pop(0)
        return self.default_text


@dataclass
class FakeSynthesizer:
    """In-memory Synthesizer double returning deterministic 20 ms PCM chunks."""

    frames_per_call: int = 10
    calls: list[str] = field(default_factory=list)

    def synthesize_pcm(self, text: str) -> bytes:
        self.calls.append(text)
        # 16 kHz mono s16le: 320 samples * 2 bytes = 640 bytes per 20 ms frame
        return b"\x01\x00" * (320 * self.frames_per_call)


@dataclass
class FakeVad:
    """In-memory 32 ms Silero VAD double."""

    speech_flags: list[bool] = field(default_factory=list)
    default_speech: bool = False

    def is_speech(self, pcm_frame: bytes) -> bool:
        if self.speech_flags:
            return self.speech_flags.pop(0)
        return self.default_speech


@dataclass
class FakeTurnDetector:
    """In-memory Smart Turn v3.2 double."""

    complete: bool = True

    def is_complete(self, pcm: bytes) -> bool:
        return self.complete
