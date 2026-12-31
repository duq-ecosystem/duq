from __future__ import annotations

import hashlib
import json
from pathlib import Path

import pytest

from duq_voice.__main__ import _health_target, _healthcheck, _LazySpeechRuntime
from duq_voice.config import ConfigError, Settings
from duq_voice.models import (
    ModelPaths,
    ModelVerificationError,
    _ssl_context,
    all_models_present,
    ensure_models,
    verify_models,
)


def test_settings_from_env_valid(tmp_path: Path) -> None:
    env = {
        "DUQ_VOICE_GRPC_ADDR": ":9094",
        "DUQ_VOICE_MODELS_DIR": str(tmp_path),
        "DUQ_VOICE_ARBITRATION_MS": "150",
        "DUQ_VOICE_RTT_MARGIN_MS": "400",
        "DUQ_VOICE_BARGE_IN_MIN_RMS": "650.5",
        "DUQ_VOICE_SPEECH_MIN_RMS": "410.25",
    }
    settings = Settings.from_env(env)
    assert settings.grpc_addr == ":9094"
    assert settings.models_dir == tmp_path
    assert settings.arbitration_ms == 150
    assert settings.rtt_margin_ms == 400
    assert settings.barge_in_min_rms == 650.5
    assert settings.speech_min_rms == 410.25

    defaults = Settings.from_env({})
    assert defaults.grpc_addr == ":9094"
    assert defaults.models_dir == Path("/var/lib/duq/voice")
    assert defaults.arbitration_ms == 150
    assert defaults.rtt_margin_ms == 1200
    assert defaults.barge_in_min_rms == 550.0
    assert defaults.speech_min_rms == 350.0

    direct = Settings(
        grpc_addr=":9094",
        models_dir=tmp_path,
        arbitration_ms=150,
        rtt_margin_ms=1200,
    )
    assert direct.barge_in_min_rms == 550.0
    assert direct.speech_min_rms == 350.0


@pytest.mark.parametrize(
    ("override", "match"),
    [
        ({"DUQ_VOICE_GRPC_ADDR": "   "}, "DUQ_VOICE_GRPC_ADDR"),
        ({"DUQ_VOICE_MODELS_DIR": ""}, "DUQ_VOICE_MODELS_DIR"),
        ({"DUQ_VOICE_ARBITRATION_MS": "0"}, "DUQ_VOICE_ARBITRATION_MS"),
        ({"DUQ_VOICE_ARBITRATION_MS": "abc"}, "DUQ_VOICE_ARBITRATION_MS"),
        ({"DUQ_VOICE_RTT_MARGIN_MS": "-1"}, "DUQ_VOICE_RTT_MARGIN_MS"),
        ({"DUQ_VOICE_BARGE_IN_MIN_RMS": "-0.1"}, "DUQ_VOICE_BARGE_IN_MIN_RMS"),
        ({"DUQ_VOICE_BARGE_IN_MIN_RMS": "nan"}, "DUQ_VOICE_BARGE_IN_MIN_RMS"),
        ({"DUQ_VOICE_BARGE_IN_MIN_RMS": "bad"}, "DUQ_VOICE_BARGE_IN_MIN_RMS"),
        ({"DUQ_VOICE_SPEECH_MIN_RMS": "-0.1"}, "DUQ_VOICE_SPEECH_MIN_RMS"),
        ({"DUQ_VOICE_SPEECH_MIN_RMS": "nan"}, "DUQ_VOICE_SPEECH_MIN_RMS"),
        ({"DUQ_VOICE_SPEECH_MIN_RMS": "bad"}, "DUQ_VOICE_SPEECH_MIN_RMS"),
    ],
)
def test_settings_from_env_fail_fast(tmp_path: Path, override: dict[str, str], match: str) -> None:
    env = {
        "DUQ_VOICE_MODELS_DIR": str(tmp_path),
        **override,
    }
    with pytest.raises(ConfigError, match=match):
        Settings.from_env(env)


def test_verify_models_passes_with_matching_sha256(tmp_path: Path) -> None:
    payload = b"dummy-onnx-weights"
    digest = hashlib.sha256(payload).hexdigest()
    (tmp_path / "silero_vad.onnx").write_bytes(payload)
    manifest = tmp_path / "models.json"
    manifest.write_text(
        json.dumps(
            {
                "version": 1,
                "models": {
                    "silero_vad": {
                        "filename": "silero_vad.onnx",
                        "url": "https://example.com/silero_vad.onnx",
                        "sha256": digest,
                    }
                },
            }
        )
    )
    paths = verify_models(tmp_path, manifest)
    assert paths.get("silero_vad") == tmp_path / "silero_vad.onnx"


def test_verify_models_fails_on_missing_or_corrupt_file(tmp_path: Path) -> None:
    manifest = tmp_path / "models.json"
    manifest.write_text(
        json.dumps(
            {
                "version": 1,
                "models": {
                    "silero_vad": {
                        "filename": "silero_vad.onnx",
                        "url": "https://example.com/silero_vad.onnx",
                        "sha256": "a" * 64,
                    }
                },
            }
        )
    )
    with pytest.raises(ModelVerificationError, match="missing"):
        verify_models(tmp_path, manifest)

    (tmp_path / "silero_vad.onnx").write_bytes(b"corrupt")
    with pytest.raises(ModelVerificationError, match="sha256 mismatch"):
        verify_models(tmp_path, manifest)


def test_all_models_present_and_healthcheck(tmp_path: Path) -> None:
    manifest = tmp_path / "models.json"
    manifest.write_text(
        json.dumps(
            {
                "version": 1,
                "models": {
                    "silero_vad": {
                        "filename": "silero_vad.onnx",
                        "url": "https://example.com/silero_vad.onnx",
                        "sha256": "a" * 64,
                    }
                },
            }
        )
    )
    assert all_models_present(tmp_path, manifest) is False
    (tmp_path / "silero_vad.onnx").write_bytes(b"ok")
    assert all_models_present(tmp_path, manifest) is True
    assert _health_target(":9094") == "127.0.0.1:9094"
    assert _health_target("0.0.0.0:9094") == "127.0.0.1:9094"
    assert _healthcheck("127.0.0.1:1", timeout=0.2) == 1

    runtime = _LazySpeechRuntime(tmp_path, manifest)
    with pytest.raises(RuntimeError, match="not loaded"):
        runtime.create_vad()
    with pytest.raises(RuntimeError, match="not loaded"):
        runtime.create_turn_detector()
    seen_paths: list[Path] = []
    runtime._paths = ModelPaths(
        {
            "silero_vad": tmp_path / "silero_vad.onnx",
            "smart_turn": tmp_path / "smart-turn.onnx",
        }
    )
    with pytest.MonkeyPatch.context() as mp:
        mp.setattr("duq_voice.speech.SileroVad", lambda p: seen_paths.append(p) or "vad-ok")
        mp.setattr(
            "duq_voice.speech.SmartTurnDetector", lambda p: seen_paths.append(p) or "turn-ok"
        )
        assert runtime.create_vad() == "vad-ok"
        assert runtime.create_turn_detector() == "turn-ok"
    assert seen_paths == [tmp_path / "silero_vad.onnx", tmp_path / "smart-turn.onnx"]


def test_ensure_models_downloads_with_debian_ca_fallback(monkeypatch, tmp_path: Path) -> None:
    import io

    payload = b"vad-weights-payload"
    digest = hashlib.sha256(payload).hexdigest()
    fake_ca = tmp_path / "ca-bundle.crt"
    fake_ca.write_text("dummy")

    captured_cafiles: list[str | None] = []
    monkeypatch.delenv("SSL_CERT_FILE", raising=False)
    monkeypatch.setattr(
        "duq_voice.models.ssl.create_default_context",
        lambda cafile=None: captured_cafiles.append(cafile) or "fake-ctx",
    )
    assert _ssl_context(fake_ca) == "fake-ctx"
    assert captured_cafiles == [str(fake_ca)]

    captured_urls: list[tuple[str, object]] = []

    def _fake_urlopen(url: str, *, context: object = None, timeout: float = 60.0):
        assert timeout == 60
        captured_urls.append((url, context))
        return io.BytesIO(payload)

    monkeypatch.setattr("duq_voice.models.urllib.request.urlopen", _fake_urlopen)
    monkeypatch.setattr("duq_voice.models._DEBIAN_CA_BUNDLE", fake_ca)

    models_dir = tmp_path / "models"
    manifest = tmp_path / "models.json"
    manifest.write_text(
        json.dumps(
            {
                "version": 1,
                "models": {
                    "silero_vad": {
                        "filename": "silero_vad.onnx",
                        "url": "https://example.com/silero_vad.onnx",
                        "sha256": digest,
                    }
                },
            }
        )
    )
    paths = ensure_models(models_dir, manifest)
    assert paths.get("silero_vad").read_bytes() == payload
    assert captured_urls == [("https://example.com/silero_vad.onnx", "fake-ctx")]


def test_models_manifest_includes_speaker_embedding_and_lazy_runtime(tmp_path: Path) -> None:
    manifest_path = Path(__file__).resolve().parents[1] / "src" / "duq_voice" / "models.json"
    data = json.loads(manifest_path.read_text())
    spec = data["models"]["speaker_embedding"]
    assert spec["filename"] == "3dspeaker_speech_campplus_sv_en_voxceleb_16k.onnx"
    assert spec["url"].endswith("3dspeaker_speech_campplus_sv_en_voxceleb_16k.onnx")
    assert spec["sha256"] == "98daf9bcf1c8abf3db374fec4c27a5eda7c58705bb3f180d057b085a72a88bb5"

    runtime = _LazySpeechRuntime(tmp_path, manifest_path, speaker_threshold=0.5)
    assert runtime.has_owner() is False
    assert runtime.verify(b"\x00" * 16000) == (True, 1.0)
    assert runtime.verify_barge_in(b"\x00" * 16000) == (True, 1.0)
    with pytest.raises(RuntimeError, match="not loaded"):
        runtime.extract_embedding(b"\x00" * 16000)
    with pytest.raises(RuntimeError, match="not loaded"):
        runtime.set_owner_embedding([1.0, 0.0])

    # Verify _LazySpeechRuntime.verify_barge_in forwards to SherpaSpeakerVerifier.verify_barge_in
    barge_calls: list[bytes] = []

    class _FakeSherpaVerifier:
        def verify_barge_in(self, pcm_s16le: bytes) -> tuple[bool, float]:
            barge_calls.append(pcm_s16le)
            return True, 0.19

    runtime._speaker_verifier = _FakeSherpaVerifier()  # type: ignore[assignment]
    sample_pcm = b"\x05\x00" * 8000
    assert runtime.verify_barge_in(sample_pcm) == (True, 0.19)
    assert barge_calls == [sample_pcm]
