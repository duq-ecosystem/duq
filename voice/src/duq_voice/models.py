from __future__ import annotations

import hashlib
import json
import os
import shutil
import ssl
import tarfile
import urllib.request
from dataclasses import dataclass
from pathlib import Path

_DEBIAN_CA_BUNDLE = Path("/etc/ssl/certs/ca-certificates.crt")


def _ssl_context(ca_bundle: Path = _DEBIAN_CA_BUNDLE) -> ssl.SSLContext:
    cafile = os.environ.get("SSL_CERT_FILE")
    if not cafile and ca_bundle.is_file():
        cafile = str(ca_bundle)
    return ssl.create_default_context(cafile=cafile or None)


def _download_url(url: str, dest: Path, *, ca_bundle: Path = _DEBIAN_CA_BUNDLE) -> None:
    ctx = _ssl_context(ca_bundle)
    with urllib.request.urlopen(url, context=ctx, timeout=60) as resp, dest.open("wb") as out:
        shutil.copyfileobj(resp, out)


class ModelVerificationError(RuntimeError):
    """Raised when a model file is missing or fails SHA-256 verification."""


@dataclass(frozen=True, slots=True)
class ModelPaths:
    """Verified filesystem paths for pinned model artifacts."""

    paths: dict[str, Path]

    def get(self, name: str) -> Path:
        if name not in self.paths:
            raise ModelVerificationError(f"model {name!r} not present in manifest")
        return self.paths[name]


def ensure_models(models_dir: Path, manifest_path: Path) -> ModelPaths:
    """Download any missing model files/archives into models_dir, then verify all SHA-256s."""
    if not manifest_path.is_file():
        raise ModelVerificationError(f"manifest not found: {manifest_path}")

    raw = json.loads(manifest_path.read_text(encoding="utf-8"))
    models = raw.get("models")
    if not isinstance(models, dict):
        raise ModelVerificationError(f"invalid manifest format in {manifest_path}")

    models_dir.mkdir(parents=True, exist_ok=True)
    downloaded_archives: set[str] = set()

    for name, entry in models.items():
        if not isinstance(entry, dict):
            raise ModelVerificationError(f"invalid entry for model {name!r}")
        filename = entry.get("filename")
        if not isinstance(filename, str):
            raise ModelVerificationError(f"missing filename for model {name!r}")

        target = models_dir / filename
        if target.is_file():
            continue

        archive_url = entry.get("archive_url")
        url = entry.get("url")
        if isinstance(archive_url, str) and archive_url:
            if archive_url not in downloaded_archives:
                tmp_arc = models_dir / ".download.tar.bz2.tmp"
                _download_url(archive_url, tmp_arc)
                with tarfile.open(tmp_arc, mode="r:bz2") as tf:
                    tf.extractall(models_dir, filter="data")
                tmp_arc.unlink(missing_ok=True)
                downloaded_archives.add(archive_url)
        elif isinstance(url, str) and url:
            target.parent.mkdir(parents=True, exist_ok=True)
            tmp = target.with_suffix(target.suffix + ".tmp")
            _download_url(url, tmp)
            tmp.replace(target)

    return verify_models(models_dir, manifest_path)


def all_models_present(models_dir: Path, manifest_path: Path) -> bool:
    """Return True when every model file listed in manifest_path already exists under models_dir."""
    if not manifest_path.is_file():
        return False
    raw = json.loads(manifest_path.read_text(encoding="utf-8"))
    models = raw.get("models")
    if not isinstance(models, dict) or not models:
        return False
    for entry in models.values():
        if not isinstance(entry, dict):
            return False
        filename = entry.get("filename")
        if not isinstance(filename, str) or not (models_dir / filename).is_file():
            return False
    return True


def verify_models(models_dir: Path, manifest_path: Path) -> ModelPaths:
    """Verify every model entry in manifest_path exists under models_dir and matches SHA-256."""
    if not manifest_path.is_file():
        raise ModelVerificationError(f"manifest not found: {manifest_path}")

    raw = json.loads(manifest_path.read_text(encoding="utf-8"))
    models = raw.get("models")
    if not isinstance(models, dict):
        raise ModelVerificationError(f"invalid manifest format in {manifest_path}")

    verified: dict[str, Path] = {}
    for name, entry in models.items():
        if not isinstance(entry, dict):
            raise ModelVerificationError(f"invalid entry for model {name!r}")
        filename = entry.get("filename")
        expected_sha = entry.get("sha256")
        if not isinstance(filename, str) or not isinstance(expected_sha, str):
            raise ModelVerificationError(f"missing filename or sha256 for model {name!r}")

        target = models_dir / filename
        if not target.is_file():
            raise ModelVerificationError(f"missing model file for {name!r}: {target}")

        actual_sha = _sha256_file(target)
        if actual_sha.lower() != expected_sha.lower():
            raise ModelVerificationError(
                f"sha256 mismatch for {name!r} ({target}): "
                f"expected {expected_sha}, got {actual_sha}"
            )
        verified[name] = target

    return ModelPaths(paths=verified)


def _sha256_file(path: Path) -> str:
    hasher = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(65536), b""):
            hasher.update(chunk)
    return hasher.hexdigest()
