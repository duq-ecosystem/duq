from __future__ import annotations

import ctypes
import ctypes.util
import functools
import io
import math
import re
import struct
import threading
import wave
from pathlib import Path
from typing import Protocol, runtime_checkable

import numpy as np

_OPUS_APPLICATION_VOIP = 2048
_OPUS_APPLICATION_AUDIO = 2049
_libopus: ctypes.CDLL | None = None


def _load_libopus() -> ctypes.CDLL:
    global _libopus
    if _libopus is not None:
        return _libopus
    name = ctypes.util.find_library("opus") or "libopus.so.0"
    lib = ctypes.CDLL(name)
    lib.opus_encoder_create.argtypes = [
        ctypes.c_int32,
        ctypes.c_int,
        ctypes.c_int,
        ctypes.POINTER(ctypes.c_int),
    ]
    lib.opus_encoder_create.restype = ctypes.c_void_p
    lib.opus_encode.argtypes = [
        ctypes.c_void_p,
        ctypes.c_char_p,
        ctypes.c_int,
        ctypes.c_char_p,
        ctypes.c_int32,
    ]
    lib.opus_encode.restype = ctypes.c_int32
    lib.opus_encoder_destroy.argtypes = [ctypes.c_void_p]
    lib.opus_encoder_destroy.restype = None
    lib.opus_decoder_create.argtypes = [
        ctypes.c_int32,
        ctypes.c_int,
        ctypes.POINTER(ctypes.c_int),
    ]
    lib.opus_decoder_create.restype = ctypes.c_void_p
    lib.opus_decode.argtypes = [
        ctypes.c_void_p,
        ctypes.c_char_p,
        ctypes.c_int32,
        ctypes.c_char_p,
        ctypes.c_int,
        ctypes.c_int,
    ]
    lib.opus_decode.restype = ctypes.c_int
    lib.opus_decoder_destroy.argtypes = [ctypes.c_void_p]
    lib.opus_decoder_destroy.restype = None
    _libopus = lib
    return lib


class _OpusEncoder:
    def __init__(self, sample_rate: int, channels: int, application: int) -> None:
        self._lib = _load_libopus()
        err = ctypes.c_int(0)
        self._state: int | None = self._lib.opus_encoder_create(
            sample_rate, channels, application, ctypes.byref(err)
        )
        if not self._state or err.value != 0:
            raise RuntimeError(f"opus_encoder_create failed: {err.value}")

    def encode(self, pcm: bytes, frame_samples: int) -> bytes:
        out = ctypes.create_string_buffer(4000)
        n = int(self._lib.opus_encode(self._state, pcm, frame_samples, out, len(out)))
        if n < 0:
            raise RuntimeError(f"opus_encode failed: {n}")
        return out.raw[:n]

    def __del__(self) -> None:
        state = getattr(self, "_state", None)
        if state:
            self._lib.opus_encoder_destroy(state)
            self._state = None


class _OpusDecoder:
    def __init__(self, sample_rate: int, channels: int) -> None:
        self._lib = _load_libopus()
        self._channels = channels
        err = ctypes.c_int(0)
        self._state: int | None = self._lib.opus_decoder_create(
            sample_rate, channels, ctypes.byref(err)
        )
        if not self._state or err.value != 0:
            raise RuntimeError(f"opus_decoder_create failed: {err.value}")

    def decode(self, packet: bytes, max_frame_samples: int) -> bytes:
        out = ctypes.create_string_buffer(max_frame_samples * self._channels * 2)
        samples = int(
            self._lib.opus_decode(self._state, packet, len(packet), out, max_frame_samples, 0)
        )
        if samples < 0:
            raise RuntimeError(f"opus_decode failed: {samples}")
        return out.raw[: samples * self._channels * 2]

    def __del__(self) -> None:
        state = getattr(self, "_state", None)
        if state:
            self._lib.opus_decoder_destroy(state)
            self._state = None


SAMPLE_RATE = 16000
CHANNELS = 1
FRAME_SAMPLES = 320  # 20 ms @ 16 kHz
FRAME_BYTES = FRAME_SAMPLES * 2  # 16-bit signed LE
MAX_OPUS_FRAME_SAMPLES = 1920  # 120 ms @ 16 kHz (RFC 6716 max)
PRE_SKIP_48K = 312
PRE_SKIP_16K = 104

_CLAUSE_SPLIT_RE = re.compile(r"([.,!?;:—\n])")
_SENTENCE_END_CHARS = frozenset(".!?…\n")
_MD_LINK_RE = re.compile(r"\[([^\]]+)\]\([^)]+\)")
_MD_HEADING_RE = re.compile(r"(?m)^\s*#{1,6}\s*")
_MD_INLINE_RE = re.compile(r"(\*\*|__|`)")
_MD_ITALIC_STAR_RE = re.compile(r"(?<!\w)\*([^*]+)\*(?!\w)")
_WHITESPACE_RE = re.compile(r"\s+")


@runtime_checkable
class Recognizer(Protocol):
    """Single-method ASR interface (architecture rule A-4)."""

    def transcribe_pcm(self, pcm: bytes) -> str: ...


@runtime_checkable
class Synthesizer(Protocol):
    """Single-method TTS interface (architecture rule A-4)."""

    def synthesize_pcm(self, text: str) -> bytes: ...


@runtime_checkable
class VadDetector(Protocol):
    """32 ms VAD window interface."""

    def is_speech(self, pcm_frame: bytes) -> bool: ...


@runtime_checkable
class TurnDetector(Protocol):
    """Semantic end-of-turn detector interface."""

    def is_complete(self, pcm: bytes) -> bool: ...


@runtime_checkable
class SpeechDenoiser(Protocol):
    """20 ms streaming neural speech enhancement interface."""

    def denoise_frame(self, pcm_frame: bytes) -> bytes: ...

    def reset(self) -> None: ...


@runtime_checkable
class SpeakerVerifier(Protocol):
    """Speaker embedding extraction and single-owner verification interface."""

    def extract_embedding(self, pcm_s16le: bytes) -> list[float]: ...

    def verify(self, pcm_s16le: bytes) -> tuple[bool, float]: ...

    def set_owner_embedding(
        self, embedding: list[float], threshold: float | None = None
    ) -> tuple[bool, int]: ...

    def has_owner(self) -> bool: ...


def split_clauses(text: str, min_chars: int = 12) -> list[str]:
    """Split text into speakable clauses at punctuation once length >= min_chars."""
    stripped = text.strip()
    if not stripped:
        return []

    parts = _CLAUSE_SPLIT_RE.split(stripped)
    clauses: list[str] = []
    buf = ""
    for part in parts:
        buf += part
        if _CLAUSE_SPLIT_RE.fullmatch(part) and len(buf.strip()) >= min_chars:
            clauses.append(buf.strip())
            buf = ""
    if buf.strip():
        if clauses and len(buf.strip()) < 3 and not _CLAUSE_SPLIT_RE.search(buf):
            clauses[-1] = f"{clauses[-1]} {buf.strip()}".strip()
        else:
            clauses.append(buf.strip())
    return clauses


def clean_tts_text(text: str) -> str:
    """Strip common Markdown syntax so TTS reads clean natural prose."""
    cleaned = _MD_LINK_RE.sub(r"\1", text)
    cleaned = _MD_HEADING_RE.sub("", cleaned)
    cleaned = _MD_INLINE_RE.sub("", cleaned)
    cleaned = _MD_ITALIC_STAR_RE.sub(r"\1", cleaned)
    return _WHITESPACE_RE.sub(" ", cleaned).strip()


def split_sentences(text: str) -> list[str]:
    """Split text into sentences on terminal punctuation while preserving commas."""
    stripped = text.strip()
    if not stripped:
        return []
    sentences: list[str] = []
    start = 0
    i = 0
    n = len(stripped)
    while i < n:
        if stripped[i] in _SENTENCE_END_CHARS:
            while i < n and stripped[i] in _SENTENCE_END_CHARS:
                i += 1
            chunk = stripped[start:i].strip()
            if chunk:
                sentences.append(chunk)
            start = i
        else:
            i += 1
    tail = stripped[start:].strip()
    if tail:
        sentences.append(tail)
    return sentences


def encode_opus_frame(pcm_frame: bytes) -> bytes:
    """Encode a 20 ms 16 kHz mono s16le PCM frame (640 bytes) into an Opus packet."""
    padded = pcm_frame.ljust(FRAME_BYTES, b"\x00")[:FRAME_BYTES]
    encoder = _OpusEncoder(SAMPLE_RATE, CHANNELS, _OPUS_APPLICATION_VOIP)
    return encoder.encode(padded, FRAME_SAMPLES)


class OpusFrameDecoder:
    """Stateful 16 kHz mono Opus decoder preserving LPC/MDCT state across 20 ms frames."""

    def __init__(self) -> None:
        self._decoder: _OpusDecoder | None = None

    def decode(self, opus_frame: bytes) -> bytes:
        if self._decoder is None:
            self._decoder = _OpusDecoder(SAMPLE_RATE, CHANNELS)
        return self._decoder.decode(opus_frame, FRAME_SAMPLES)

    def reset(self) -> None:
        self._decoder = None


def decode_opus_frame(opus_frame: bytes) -> bytes:
    """Decode an Opus packet into 20 ms 16 kHz mono s16le PCM (640 bytes)."""
    decoder = _OpusDecoder(SAMPLE_RATE, CHANNELS)
    return decoder.decode(opus_frame, FRAME_SAMPLES)


def pcm_to_opus_frames(pcm: bytes) -> list[bytes]:
    """Split PCM s16le into 20 ms Opus frames using a single stateful encoder."""
    if not pcm:
        return []
    encoder = _OpusEncoder(SAMPLE_RATE, CHANNELS, _OPUS_APPLICATION_VOIP)
    frames: list[bytes] = []
    for offset in range(0, len(pcm), FRAME_BYTES):
        chunk = pcm[offset : offset + FRAME_BYTES]
        if len(chunk) < FRAME_BYTES:
            chunk = chunk.ljust(FRAME_BYTES, b"\x00")
        frames.append(encoder.encode(chunk, FRAME_SAMPLES))
    return frames


class OggOpusWriter:
    """Stateful RFC 7845 single-stream Ogg/Opus muxer supporting chunked PCM writes."""

    def __init__(self, serial: int = 0x44555156) -> None:
        self._serial = serial
        self._encoder = _OpusEncoder(SAMPLE_RATE, CHANNELS, _OPUS_APPLICATION_AUDIO)
        self._page_seq = 0
        self._pcm_buf = bytearray()
        self._pkt_buf: list[bytes] = []
        self._total_samples_16k = 0
        self._flushed_frames = 0
        self._headers_sent = False

    def headers(self) -> bytes:
        """Return Page 0 (OpusHead) and Page 1 (OpusTags) once."""
        if self._headers_sent:
            return b""
        self._headers_sent = True
        opus_head = struct.pack(
            "<8sBBHIhB",
            b"OpusHead",
            1,
            CHANNELS,
            PRE_SKIP_48K,
            SAMPLE_RATE,
            0,
            0,
        )
        p0 = _ogg_page(self._serial, 0, 0x02, 0, [opus_head])
        vendor = b"duq-voice"
        opus_tags = b"OpusTags" + struct.pack("<I", len(vendor)) + vendor + struct.pack("<I", 0)
        p1 = _ogg_page(self._serial, 1, 0x00, 0, [opus_tags])
        self._page_seq = 2
        return p0 + p1

    def write_pcm(self, pcm: bytes) -> bytes:
        """Buffer 16 kHz mono s16le PCM and emit complete intermediate Ogg pages."""
        out = bytearray()
        if not self._headers_sent:
            out.extend(self.headers())
        if pcm:
            self._pcm_buf.extend(pcm)
            self._total_samples_16k += len(pcm) // 2
        while len(self._pcm_buf) >= FRAME_BYTES:
            frame = bytes(self._pcm_buf[:FRAME_BYTES])
            del self._pcm_buf[:FRAME_BYTES]
            self._pkt_buf.append(bytes(self._encoder.encode(frame, FRAME_SAMPLES)))
        while len(self._pkt_buf) > 50:
            batch = self._pkt_buf[:50]
            del self._pkt_buf[:50]
            self._flushed_frames += len(batch)
            granule = self._flushed_frames * 960
            out.extend(_ogg_page(self._serial, self._page_seq, 0x00, granule, batch))
            self._page_seq += 1
        return bytes(out)

    def finish(self) -> bytes:
        """Flush trailing pre-skip padding and emit the final EOS Ogg page."""
        out = bytearray()
        if not self._headers_sent:
            out.extend(self.headers())
        if self._total_samples_16k == 0:
            self._pkt_buf.append(bytes(self._encoder.encode(bytes(FRAME_BYTES), FRAME_SAMPLES)))
            end_granule = PRE_SKIP_48K
        else:
            self._pcm_buf.extend(bytes(PRE_SKIP_16K * 2))
            rem = len(self._pcm_buf) % FRAME_BYTES
            if rem != 0:
                self._pcm_buf.extend(bytes(FRAME_BYTES - rem))
            while len(self._pcm_buf) >= FRAME_BYTES:
                frame = bytes(self._pcm_buf[:FRAME_BYTES])
                del self._pcm_buf[:FRAME_BYTES]
                self._pkt_buf.append(bytes(self._encoder.encode(frame, FRAME_SAMPLES)))
            while len(self._pkt_buf) > 50:
                batch = self._pkt_buf[:50]
                del self._pkt_buf[:50]
                self._flushed_frames += len(batch)
                granule = self._flushed_frames * 960
                out.extend(_ogg_page(self._serial, self._page_seq, 0x00, granule, batch))
                self._page_seq += 1
            raw_end = (self._flushed_frames + len(self._pkt_buf)) * 960
            end_granule = min(raw_end, PRE_SKIP_48K + self._total_samples_16k * 3)
        out.extend(_ogg_page(self._serial, self._page_seq, 0x04, end_granule, self._pkt_buf))
        self._pkt_buf.clear()
        self._page_seq += 1
        return bytes(out)


def encode_ogg_opus(pcm: bytes) -> bytes:
    """Encode 16 kHz mono s16le PCM into an in-memory RFC 7845 Ogg/Opus byte stream."""
    writer = OggOpusWriter()
    return writer.write_pcm(pcm) + writer.finish()


def decode_ogg_opus(ogg_bytes: bytes) -> tuple[bytes, int]:
    """Decode an in-memory Ogg/Opus byte stream into (pcm_s16le_16khz, duration_ms)."""
    packets = _parse_ogg_packets(ogg_bytes)
    channels = CHANNELS
    pre_skip_48k = 0
    for pkt in packets:
        if pkt.startswith(b"OpusHead") and len(pkt) >= 19:
            head_ch = pkt[9]
            if head_ch in (1, 2):
                channels = head_ch
            pre_skip_48k = struct.unpack_from("<H", pkt, 10)[0]
            break

    decoder = _OpusDecoder(SAMPLE_RATE, channels)
    pcm_out = bytearray()
    for pkt in packets:
        if pkt.startswith(b"OpusHead") or pkt.startswith(b"OpusTags") or not pkt:
            continue
        decoded = decoder.decode(pkt, MAX_OPUS_FRAME_SAMPLES)
        if channels == 2 and len(decoded) >= 4:
            arr = np.frombuffer(decoded, dtype=np.int16).astype(np.float32).reshape(-1, 2)
            decoded = np.round(arr.mean(axis=1)).astype(np.int16).tobytes()
        pcm_out.extend(decoded)

    trim_bytes = (pre_skip_48k // 3) * 2
    if trim_bytes > 0 and len(pcm_out) > trim_bytes:
        del pcm_out[:trim_bytes]
    elif trim_bytes > 0:
        pcm_out.clear()

    duration_ms = int((len(pcm_out) // 2) * 1000 / SAMPLE_RATE)
    return bytes(pcm_out), duration_ms


def resample_pcm_s16le(pcm: bytes, src_rate: int, dst_rate: int = SAMPLE_RATE) -> bytes:
    """Band-limited Fourier resampler for finite 16-bit signed LE mono PCM buffers."""
    if src_rate <= 0 or dst_rate <= 0 or src_rate == dst_rate or len(pcm) < 2:
        return pcm
    arr = np.frombuffer(pcm[: len(pcm) - (len(pcm) % 2)], dtype=np.int16).astype(np.float32)
    out_len = max(1, round(len(arr) * dst_rate / src_rate))
    spec = np.fft.rfft(arr)
    out_bins = out_len // 2 + 1
    if out_bins < len(spec):
        spec = spec[:out_bins]
    elif out_bins > len(spec):
        spec = np.pad(spec, (0, out_bins - len(spec)))
    resampled = np.fft.irfft(spec, n=out_len) * (out_len / len(arr))
    return bytes(np.clip(np.round(resampled), -32768, 32767).astype(np.int16).tobytes())


def decode_wav_pcm(wav_bytes: bytes) -> tuple[bytes, int]:
    """Decode WAV bytes and normalize channels/sample-width/rate into 16 kHz mono s16le PCM."""
    with wave.open(io.BytesIO(wav_bytes), "rb") as wf:
        n_frames = wf.getnframes()
        raw = wf.readframes(n_frames)
        rate = wf.getframerate() or SAMPLE_RATE
        channels = max(1, wf.getnchannels())
        width = wf.getsampwidth()

    duration_ms = int((n_frames * 1000) / rate)
    if not raw or n_frames == 0:
        return b"", duration_ms

    if width == 1:
        samples = (np.frombuffer(raw, dtype=np.uint8).astype(np.float32) - 128.0) * 256.0
    elif width == 4:
        samples = np.frombuffer(raw, dtype=np.int32).astype(np.float32) / 65536.0
    else:
        samples = np.frombuffer(raw[: len(raw) - (len(raw) % 2)], dtype=np.int16).astype(np.float32)

    if channels > 1 and samples.size >= channels:
        usable = (samples.size // channels) * channels
        samples = samples[:usable].reshape(-1, channels).mean(axis=1)

    mono_pcm = np.clip(np.round(samples), -32768, 32767).astype(np.int16).tobytes()
    if rate != SAMPLE_RATE:
        mono_pcm = resample_pcm_s16le(mono_pcm, rate, SAMPLE_RATE)
    return mono_pcm, duration_ms


@functools.lru_cache(maxsize=1)
def _ogg_crc_table() -> tuple[int, ...]:
    table: list[int] = []
    for idx in range(256):
        crc = idx << 24
        for _ in range(8):
            crc = ((crc << 1) ^ 0x04C11DB7) & 0xFFFFFFFF if crc & 0x80000000 else (crc << 1)
        table.append(crc & 0xFFFFFFFF)
    return tuple(table)


def _ogg_crc(data: bytes) -> int:
    table = _ogg_crc_table()
    crc = 0
    for byte in data:
        crc = ((crc << 8) & 0xFFFFFFFF) ^ table[((crc >> 24) ^ byte) & 0xFF]
    return crc


def _ogg_page(serial: int, seq: int, header_type: int, granule: int, packets: list[bytes]) -> bytes:
    lacing = bytearray()
    body = bytearray()
    for pkt in packets:
        remaining = len(pkt)
        while remaining >= 255:
            lacing.append(255)
            remaining -= 255
        lacing.append(remaining)
        body.extend(pkt)

    header = struct.pack(
        "<4sBBqIIIB",
        b"OggS",
        0,
        header_type,
        granule,
        serial,
        seq,
        0,  # CRC placeholder
        len(lacing),
    )
    page = bytearray(header + lacing + body)
    crc = _ogg_crc(bytes(page))
    struct.pack_into("<I", page, 22, crc)
    return bytes(page)


def _parse_ogg_packets(data: bytes) -> list[bytes]:
    packets: list[bytes] = []
    pos = 0
    current = bytearray()
    while pos + 27 <= len(data):
        if data[pos : pos + 4] != b"OggS":
            break
        n_segs = data[pos + 26]
        seg_start = pos + 27
        seg_end = seg_start + n_segs
        if seg_end > len(data):
            break
        seg_table = data[seg_start:seg_end]
        payload_pos = seg_end
        for seg_len in seg_table:
            current.extend(data[payload_pos : payload_pos + seg_len])
            payload_pos += seg_len
            if seg_len < 255:
                packets.append(bytes(current))
                current.clear()
        pos = payload_pos
    if current:
        packets.append(bytes(current))
    return packets


def pcm_rms(pcm: bytes) -> float:
    """Compute int16 RMS amplitude (0..32768) of a 16-bit signed LE PCM buffer."""
    n = len(pcm) - (len(pcm) % 2)
    if n <= 0:
        return 0.0
    samples = np.frombuffer(pcm[:n], dtype=np.int16).astype(np.float32)
    return float(np.sqrt(np.mean(samples * samples)))


class GtcrnDenoiser:
    """Streaming GTCRN neural speech denoiser over sherpa-onnx (20 ms frame-aligned)."""

    _PRIME_BYTES: int = 448 * 2
    _DITHER_LSB: float = 1.5

    def __init__(self, model_path: Path) -> None:
        import sherpa_onnx

        cfg = sherpa_onnx.OnlineSpeechDenoiserConfig(
            model=sherpa_onnx.OfflineSpeechDenoiserModelConfig(
                gtcrn=sherpa_onnx.OfflineSpeechDenoiserGtcrnModelConfig(model=str(model_path)),
                num_threads=1,
            )
        )
        self._denoiser = sherpa_onnx.OnlineSpeechDenoiser(cfg)
        self._fifo = bytearray(self._PRIME_BYTES)
        self._rng = np.random.default_rng(0x44555156)

    def denoise_frame(self, pcm_frame: bytes) -> bytes:
        padded = pcm_frame.ljust(FRAME_BYTES, b"\x00")[:FRAME_BYTES]
        samples = np.frombuffer(padded, dtype=np.int16).astype(np.float32) / 32768.0
        denoised = self._denoiser(samples, SAMPLE_RATE)
        out_arr = np.asarray(denoised.samples, dtype=np.float32)
        if out_arr.size:
            tpdf = (
                self._rng.random(out_arr.size, dtype=np.float32)
                - self._rng.random(out_arr.size, dtype=np.float32)
            ) * self._DITHER_LSB
            out_i16 = np.clip(np.round(out_arr * 32768.0 + tpdf), -32768.0, 32767.0).astype(
                np.int16
            )
            self._fifo.extend(out_i16.tobytes())
        frame = bytes(self._fifo[:FRAME_BYTES])
        del self._fifo[:FRAME_BYTES]
        return frame

    def reset(self) -> None:
        self._denoiser.reset()
        self._fifo = bytearray(self._PRIME_BYTES)


class SileroVad:
    """Silero VAD wrapper over sherpa-onnx (32 ms / 512 samples @ 16 kHz)."""

    def __init__(self, model_path: Path, threshold: float = 0.55) -> None:
        import sherpa_onnx

        config = sherpa_onnx.VadModelConfig()
        config.silero_vad.model = str(model_path)
        config.silero_vad.threshold = threshold
        config.silero_vad.min_silence_duration = 0.25
        config.silero_vad.min_speech_duration = 0.096
        config.silero_vad.max_speech_duration = 20.0
        config.sample_rate = SAMPLE_RATE
        self._vad = sherpa_onnx.VoiceActivityDetector(config, buffer_size_in_seconds=60)

    def is_speech(self, pcm_frame: bytes) -> bool:
        samples = np.frombuffer(pcm_frame, dtype=np.int16).astype(np.float32) / 32768.0
        self._vad.accept_waveform(samples)
        detected = bool(self._vad.is_speech_detected())
        while not self._vad.empty():
            self._vad.pop()
        return detected

    def reset(self) -> None:
        self._vad.reset()


def _whisper_mel_filters(
    n_mels: int = 80, n_fft: int = 400, sample_rate: int = 16000
) -> np.ndarray:
    """Compute Slaney-scaled 80-mel filterbank matrix (n_mels, n_fft // 2 + 1) matching Whisper."""
    f_min, f_max = 0.0, sample_rate / 2.0
    f_sp = 200.0 / 3.0
    min_log_hz = 1000.0
    min_log_mel = min_log_hz / f_sp
    logstep = math.log(6.4) / 27.0

    def hz_to_mel(hz: float) -> float:
        if hz >= min_log_hz:
            return min_log_mel + math.log(hz / min_log_hz) / logstep
        return hz / f_sp

    def mel_to_hz(mel: float) -> float:
        if mel >= min_log_mel:
            return min_log_hz * math.exp(logstep * (mel - min_log_mel))
        return f_sp * mel

    mels = np.linspace(hz_to_mel(f_min), hz_to_mel(f_max), n_mels + 2)
    mel_freqs = np.array([mel_to_hz(float(m)) for m in mels], dtype=np.float64)
    fft_freqs = np.linspace(0.0, sample_rate / 2.0, n_fft // 2 + 1, dtype=np.float64)
    fdiff = np.diff(mel_freqs)
    ramps = mel_freqs[:, np.newaxis] - fft_freqs[np.newaxis, :]
    filters = np.zeros((n_mels, n_fft // 2 + 1), dtype=np.float64)
    for i in range(n_mels):
        lower = -ramps[i] / fdiff[i]
        upper = ramps[i + 2] / fdiff[i + 1]
        filters[i] = np.maximum(0.0, np.minimum(lower, upper))
    enorm = 2.0 / (mel_freqs[2 : n_mels + 2] - mel_freqs[:n_mels])
    filters *= enorm[:, np.newaxis]
    return filters.astype(np.float32)


_WHISPER_MEL_FILTERS = _whisper_mel_filters()
_WHISPER_HANN = np.hanning(401)[:-1].astype(np.float32)


def _whisper_log_mel(samples: np.ndarray) -> np.ndarray:
    """Compute (1, 80, 800) Whisper log-mel spectrogram from 16 kHz float32 audio (last 8 s)."""
    max_samples = 8 * SAMPLE_RATE
    if samples.size > max_samples:
        audio = samples[-max_samples:]
    elif samples.size < max_samples:
        audio = np.pad(samples, (max_samples - samples.size, 0), mode="constant")
    else:
        audio = samples

    n_fft = 400
    hop = 160
    padded = np.pad(audio.astype(np.float32), (n_fft // 2, n_fft // 2), mode="reflect")
    # Frame into 801 frames, drop last to get 800 frames matching WhisperFeatureExtractor.
    n_frames = 800
    strides = (padded.strides[0] * hop, padded.strides[0])
    frames = np.lib.stride_tricks.as_strided(padded, shape=(n_frames, n_fft), strides=strides)
    windowed = frames * _WHISPER_HANN[np.newaxis, :]
    spec = np.fft.rfft(windowed, n=n_fft, axis=1)
    magnitudes = (np.abs(spec) ** 2).astype(np.float32)
    mel_spec = _WHISPER_MEL_FILTERS @ magnitudes.T
    log_spec = np.log10(np.maximum(mel_spec, 1e-10))
    max_val = float(np.max(log_spec))
    log_spec = np.maximum(log_spec, max_val - 8.0)
    log_spec = (log_spec + 4.0) / 4.0
    result: np.ndarray[tuple[int, int, int], np.dtype[np.float32]] = log_spec[
        np.newaxis, :, :
    ].astype(np.float32)
    return result


class SmartTurnDetector:
    """Smart Turn v3.2 semantic end-of-turn detector via ONNX Runtime."""

    def __init__(self, model_path: Path, threshold: float = 0.65) -> None:
        import onnxruntime as ort

        self._session = ort.InferenceSession(str(model_path), providers=["CPUExecutionProvider"])
        self._input_name: str = self._session.get_inputs()[0].name
        self._threshold = threshold

    def is_complete(self, pcm: bytes) -> bool:
        samples = np.frombuffer(pcm, dtype=np.int16).astype(np.float32) / 32768.0
        if samples.size == 0:
            return False
        features = _whisper_log_mel(samples)
        outputs = self._session.run(None, {self._input_name: features})
        prob = float(np.asarray(outputs[0]).flat[0])
        return prob >= self._threshold


class GigaAmRecognizer:
    """GigaAM v4 punct ASR wrapper over sherpa-onnx."""

    def __init__(self, encoder: Path, decoder: Path, joiner: Path, tokens: Path) -> None:
        import sherpa_onnx

        self._recognizer = sherpa_onnx.OfflineRecognizer.from_transducer(
            encoder=str(encoder),
            decoder=str(decoder),
            joiner=str(joiner),
            tokens=str(tokens),
            num_threads=2,
            sample_rate=SAMPLE_RATE,
            feature_dim=64,
            decoding_method="greedy_search",
            model_type="nemo_transducer",
        )

    def transcribe_pcm(self, pcm: bytes) -> str:
        samples = np.frombuffer(pcm, dtype=np.int16).astype(np.float32) / 32768.0
        if samples.size == 0:
            return ""
        stream = self._recognizer.create_stream()
        stream.accept_waveform(SAMPLE_RATE, samples)
        self._recognizer.decode_stream(stream)
        return str(stream.result.text).strip()


class PiperSynthesizer:
    """Piper TTS wrapper outputting 16 kHz mono s16le PCM."""

    def __init__(self, model_path: Path, config_path: Path) -> None:
        from piper_tts import PiperVoice

        self._voice = PiperVoice.load(str(model_path), config_path=str(config_path))

    def synthesize_pcm(self, text: str) -> bytes:
        cleaned = clean_tts_text(text)
        if not cleaned:
            return b""
        buf = bytearray()
        for chunk in self._voice.synthesize(cleaned):
            buf.extend(chunk.audio_int16_bytes)
        src_rate = int(getattr(self._voice.config, "sample_rate", SAMPLE_RATE))
        if src_rate != SAMPLE_RATE and len(buf) > 0:
            return resample_pcm_s16le(bytes(buf), src_rate, SAMPLE_RATE)
        return bytes(buf)


class SherpaSpeakerVerifier:
    """Speaker embedding extraction and cosine verification over sherpa-onnx."""

    _MIN_PCM_BYTES: int = SAMPLE_RATE  # 0.5 s @ 16 kHz mono s16le

    def __init__(self, model_path: Path, default_threshold: float = 0.42) -> None:
        import sherpa_onnx

        cfg = sherpa_onnx.SpeakerEmbeddingExtractorConfig(
            model=str(model_path),
            num_threads=2,
            provider="cpu",
        )
        self._extractor = sherpa_onnx.SpeakerEmbeddingExtractor(cfg)
        self._threshold = default_threshold
        self._owner: np.ndarray | None = None
        self._lock = threading.Lock()

    def extract_embedding(self, pcm_s16le: bytes) -> list[float]:
        n = len(pcm_s16le) - (len(pcm_s16le) % 2)
        if n < self._MIN_PCM_BYTES:
            return []
        samples = np.frombuffer(pcm_s16le[:n], dtype=np.int16).astype(np.float32) / 32768.0
        stream = self._extractor.create_stream()
        stream.accept_waveform(SAMPLE_RATE, samples)
        stream.input_finished()
        raw = self._extractor.compute(stream)
        vec = np.asarray(raw, dtype=np.float32)
        norm = float(np.linalg.norm(vec))
        if norm <= 0.0 or not math.isfinite(norm):
            return []
        return [float(x) for x in (vec / norm)]

    def set_owner_embedding(
        self, embedding: list[float], threshold: float | None = None
    ) -> tuple[bool, int]:
        with self._lock:
            if not embedding:
                self._owner = None
                if threshold is not None and threshold > 0.0:
                    self._threshold = float(threshold)
                return False, 0
            vec = np.asarray(embedding, dtype=np.float32)
            expected_dim = int(self._extractor.dim)
            if expected_dim > 0 and vec.shape != (expected_dim,):
                raise ValueError(
                    f"embedding dimension mismatch: expected {expected_dim}, got {vec.shape}"
                )
            norm = float(np.linalg.norm(vec))
            if norm <= 0.0 or not math.isfinite(norm):
                raise ValueError("embedding norm must be positive and finite")
            self._owner = vec / norm
            if threshold is not None and threshold > 0.0:
                self._threshold = float(threshold)
            return True, int(vec.size)

    def has_owner(self) -> bool:
        with self._lock:
            return self._owner is not None

    def verify(self, pcm_s16le: bytes) -> tuple[bool, float]:
        with self._lock:
            owner = self._owner
            threshold = self._threshold
        if owner is None:
            return True, 1.0
        probe_list = self.extract_embedding(pcm_s16le)
        if not probe_list:
            return True, 0.0
        probe = np.asarray(probe_list, dtype=np.float32)
        score = float(np.dot(owner, probe))
        return score >= threshold, score
