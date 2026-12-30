from __future__ import annotations

import argparse
import asyncio
import contextlib
import logging
import os
import sys
from pathlib import Path
from typing import TYPE_CHECKING

import grpc
from grpc_health.v1 import health_pb2, health_pb2_grpc

from duq_voice.config import Settings
from duq_voice.models import ModelPaths, ensure_models
from duq_voice.speaker import DEFAULT_SPEAKER_THRESHOLD, speaker_threshold_from_env

if TYPE_CHECKING:
    from duq_voice.speaker import SherpaSpeakerVerifier
    from duq_voice.speech import (
        GigaAmRecognizer,
        GtcrnDenoiser,
        PiperSynthesizer,
        SileroVad,
        SmartTurnDetector,
    )


def _find_manifest() -> Path:
    manifest = Path("models.json")
    if not manifest.is_file():
        manifest = Path(__file__).with_name("models.json")
    return manifest


class _LazySpeechRuntime:
    """Loads speech ONNX models on demand (or in background when already cached)."""

    def __init__(
        self,
        models_dir: Path,
        manifest_path: Path,
        speaker_threshold: float = DEFAULT_SPEAKER_THRESHOLD,
    ) -> None:
        self._models_dir = models_dir
        self._manifest_path = manifest_path
        self._speaker_threshold = speaker_threshold
        self._lock = asyncio.Lock()
        self._paths: ModelPaths | None = None
        self._recognizer: GigaAmRecognizer | None = None
        self._synthesizer: PiperSynthesizer | None = None
        self._speaker_verifier: SherpaSpeakerVerifier | None = None

    def _load_sync(self) -> None:
        from duq_voice.speaker import SherpaSpeakerVerifier
        from duq_voice.speech import GigaAmRecognizer, PiperSynthesizer

        paths = ensure_models(self._models_dir, self._manifest_path)
        recognizer = GigaAmRecognizer(
            encoder=paths.get("giga_am_encoder"),
            decoder=paths.get("giga_am_decoder"),
            joiner=paths.get("giga_am_joiner"),
            tokens=paths.get("giga_am_tokens"),
        )
        synthesizer = PiperSynthesizer(
            model_path=paths.get("piper_model"),
            config_path=paths.get("piper_config"),
        )
        speaker_verifier = SherpaSpeakerVerifier(
            paths.get("speaker_embedding"),
            default_threshold=self._speaker_threshold,
        )
        self._paths = paths
        self._recognizer = recognizer
        self._synthesizer = synthesizer
        self._speaker_verifier = speaker_verifier

    async def ensure_loaded(self) -> None:
        if (
            self._recognizer is not None
            and self._synthesizer is not None
            and self._speaker_verifier is not None
        ):
            return
        async with self._lock:
            if (
                self._recognizer is not None
                and self._synthesizer is not None
                and self._speaker_verifier is not None
            ):
                return
            await asyncio.to_thread(self._load_sync)

    def transcribe_pcm(self, pcm_s16le: bytes) -> str:
        if self._recognizer is None:
            raise RuntimeError("speech runtime is not loaded")
        return self._recognizer.transcribe_pcm(pcm_s16le)

    def synthesize_pcm(self, text: str) -> bytes:
        if self._synthesizer is None:
            raise RuntimeError("speech runtime is not loaded")
        return self._synthesizer.synthesize_pcm(text)

    def extract_embedding(self, pcm_s16le: bytes) -> list[float]:
        if self._speaker_verifier is None:
            raise RuntimeError("speech runtime is not loaded")
        return self._speaker_verifier.extract_embedding(pcm_s16le)

    def verify(self, pcm_s16le: bytes) -> tuple[bool, float]:
        if self._speaker_verifier is None:
            return True, 1.0
        return self._speaker_verifier.verify(pcm_s16le)

    def set_owner_embedding(
        self, embedding: list[float], threshold: float | None = None
    ) -> tuple[bool, int]:
        if self._speaker_verifier is None:
            raise RuntimeError("speech runtime is not loaded")
        return self._speaker_verifier.set_owner_embedding(embedding, threshold)

    def has_owner(self) -> bool:
        if self._speaker_verifier is None:
            return False
        return self._speaker_verifier.has_owner()

    def create_vad(self) -> SileroVad:
        from duq_voice.speech import SileroVad

        if self._paths is None:
            raise RuntimeError("speech runtime is not loaded")
        return SileroVad(self._paths.get("silero_vad"))

    def create_turn_detector(self) -> SmartTurnDetector:
        from duq_voice.speech import SmartTurnDetector

        if self._paths is None:
            raise RuntimeError("speech runtime is not loaded")
        return SmartTurnDetector(self._paths.get("smart_turn"))

    def create_denoiser(self) -> GtcrnDenoiser:
        from duq_voice.speech import GtcrnDenoiser

        if self._paths is None:
            raise RuntimeError("speech runtime is not loaded")
        return GtcrnDenoiser(self._paths.get("gtcrn_denoiser"))


def _health_target(grpc_addr: str) -> str:
    addr = grpc_addr.strip()
    if addr.startswith(":"):
        return f"127.0.0.1{addr}"
    if addr.startswith("0.0.0.0:"):
        return "127.0.0.1:" + addr.removeprefix("0.0.0.0:")
    return addr


def _healthcheck(grpc_addr: str, timeout: float = 2.0) -> int:
    target = _health_target(grpc_addr)
    try:
        with grpc.insecure_channel(target) as channel:
            stub = health_pb2_grpc.HealthStub(channel)
            resp = stub.Check(health_pb2.HealthCheckRequest(service=""), timeout=timeout)
            return 0 if resp.status == health_pb2.HealthCheckResponse.SERVING else 1
    except grpc.RpcError:
        return 1


async def _serve(settings: Settings, speaker_threshold: float | None = None) -> None:
    from duq_voice.grpc_server import StreamHub, create_grpc_server

    manifest = _find_manifest()
    threshold = (
        speaker_threshold_from_env(os.environ) if speaker_threshold is None else speaker_threshold
    )
    runtime = _LazySpeechRuntime(
        settings.models_dir,
        manifest,
        speaker_threshold=threshold,
    )

    hub = StreamHub(
        recognizer=runtime,
        synthesizer=runtime,
        vad_factory=runtime.create_vad,
        turn_factory=runtime.create_turn_detector,
        denoiser_factory=runtime.create_denoiser,
        speaker_verifier=runtime,
        arbitration_ms=settings.arbitration_ms,
        rtt_margin_ms=settings.rtt_margin_ms,
        barge_in_min_rms=settings.barge_in_min_rms,
        speech_min_rms=settings.speech_min_rms,
    )

    grpc_server, _ = await create_grpc_server(
        addr=settings.grpc_addr,
        recognizer=runtime,
        synthesizer=runtime,
        hub=hub,
        ensure_ready=runtime.ensure_loaded,
    )
    await grpc_server.start()
    preload_task: asyncio.Task[None] | None = asyncio.create_task(runtime.ensure_loaded())
    try:
        await grpc_server.wait_for_termination()
    finally:
        if preload_task is not None and not preload_task.done():
            preload_task.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await preload_task
        await grpc_server.stop(grace=2)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="duq-voice")
    parser.add_argument(
        "command",
        nargs="?",
        default="serve",
        choices=["serve", "download-models", "healthcheck"],
    )
    args = parser.parse_args(argv)

    settings = Settings.from_env(os.environ)
    if args.command == "download-models":
        ensure_models(settings.models_dir, _find_manifest())
        return 0
    if args.command == "healthcheck":
        return _healthcheck(settings.grpc_addr)

    speaker_threshold = speaker_threshold_from_env(os.environ)
    logging.basicConfig(level=logging.INFO, format="%(message)s", stream=sys.stderr)
    asyncio.run(_serve(settings, speaker_threshold=speaker_threshold))
    return 0


if __name__ == "__main__":
    sys.exit(main())
