from google.protobuf.internal import containers as _containers
from google.protobuf.internal import enum_type_wrapper as _enum_type_wrapper
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class Control(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    CONTROL_UNSPECIFIED: _ClassVar[Control]
    CONTROL_START_MIC: _ClassVar[Control]
    CONTROL_HOLD: _ClassVar[Control]
    CONTROL_RESUME: _ClassVar[Control]
    CONTROL_CLEAR: _ClassVar[Control]
    CONTROL_STOP_MIC: _ClassVar[Control]
    CONTROL_RING: _ClassVar[Control]

class HudPhase(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    HUD_PHASE_UNSPECIFIED: _ClassVar[HudPhase]
    HUD_PHASE_IDLE: _ClassVar[HudPhase]
    HUD_PHASE_LISTENING: _ClassVar[HudPhase]
    HUD_PHASE_THINKING: _ClassVar[HudPhase]
    HUD_PHASE_SPEAKING: _ClassVar[HudPhase]
    HUD_PHASE_RINGING: _ClassVar[HudPhase]

class CallOutcome(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    CALL_OUTCOME_UNSPECIFIED: _ClassVar[CallOutcome]
    CALL_OUTCOME_ACCEPTED: _ClassVar[CallOutcome]
    CALL_OUTCOME_DECLINED: _ClassVar[CallOutcome]
    CALL_OUTCOME_NO_ANSWER: _ClassVar[CallOutcome]
    CALL_OUTCOME_OFFLINE: _ClassVar[CallOutcome]
CONTROL_UNSPECIFIED: Control
CONTROL_START_MIC: Control
CONTROL_HOLD: Control
CONTROL_RESUME: Control
CONTROL_CLEAR: Control
CONTROL_STOP_MIC: Control
CONTROL_RING: Control
HUD_PHASE_UNSPECIFIED: HudPhase
HUD_PHASE_IDLE: HudPhase
HUD_PHASE_LISTENING: HudPhase
HUD_PHASE_THINKING: HudPhase
HUD_PHASE_SPEAKING: HudPhase
HUD_PHASE_RINGING: HudPhase
CALL_OUTCOME_UNSPECIFIED: CallOutcome
CALL_OUTCOME_ACCEPTED: CallOutcome
CALL_OUTCOME_DECLINED: CallOutcome
CALL_OUTCOME_NO_ANSWER: CallOutcome
CALL_OUTCOME_OFFLINE: CallOutcome

class TranscribeRequest(_message.Message):
    __slots__ = ("audio", "mime_type")
    AUDIO_FIELD_NUMBER: _ClassVar[int]
    MIME_TYPE_FIELD_NUMBER: _ClassVar[int]
    audio: bytes
    mime_type: str
    def __init__(self, audio: _Optional[bytes] = ..., mime_type: _Optional[str] = ...) -> None: ...

class TranscribeResponse(_message.Message):
    __slots__ = ("text", "duration_ms")
    TEXT_FIELD_NUMBER: _ClassVar[int]
    DURATION_MS_FIELD_NUMBER: _ClassVar[int]
    text: str
    duration_ms: int
    def __init__(self, text: _Optional[str] = ..., duration_ms: _Optional[int] = ...) -> None: ...

class SynthesizeRequest(_message.Message):
    __slots__ = ("text", "format")
    TEXT_FIELD_NUMBER: _ClassVar[int]
    FORMAT_FIELD_NUMBER: _ClassVar[int]
    text: str
    format: str
    def __init__(self, text: _Optional[str] = ..., format: _Optional[str] = ...) -> None: ...

class SynthesizeChunk(_message.Message):
    __slots__ = ("seq", "audio", "duration_ms", "eof")
    SEQ_FIELD_NUMBER: _ClassVar[int]
    AUDIO_FIELD_NUMBER: _ClassVar[int]
    DURATION_MS_FIELD_NUMBER: _ClassVar[int]
    EOF_FIELD_NUMBER: _ClassVar[int]
    seq: int
    audio: bytes
    duration_ms: int
    eof: bool
    def __init__(self, seq: _Optional[int] = ..., audio: _Optional[bytes] = ..., duration_ms: _Optional[int] = ..., eof: _Optional[bool] = ...) -> None: ...

class ConverseRequest(_message.Message):
    __slots__ = ("node", "prompt")
    NODE_FIELD_NUMBER: _ClassVar[int]
    PROMPT_FIELD_NUMBER: _ClassVar[int]
    node: str
    prompt: str
    def __init__(self, node: _Optional[str] = ..., prompt: _Optional[str] = ...) -> None: ...

class ConverseResponse(_message.Message):
    __slots__ = ("started", "node")
    STARTED_FIELD_NUMBER: _ClassVar[int]
    NODE_FIELD_NUMBER: _ClassVar[int]
    started: bool
    node: str
    def __init__(self, started: _Optional[bool] = ..., node: _Optional[str] = ...) -> None: ...

class AudioUp(_message.Message):
    __slots__ = ("node", "epoch", "seq", "opus_frame", "ack_down_seq", "wake_score", "hang_up", "client_error", "call_accepted", "call_declined")
    NODE_FIELD_NUMBER: _ClassVar[int]
    EPOCH_FIELD_NUMBER: _ClassVar[int]
    SEQ_FIELD_NUMBER: _ClassVar[int]
    OPUS_FRAME_FIELD_NUMBER: _ClassVar[int]
    ACK_DOWN_SEQ_FIELD_NUMBER: _ClassVar[int]
    WAKE_SCORE_FIELD_NUMBER: _ClassVar[int]
    HANG_UP_FIELD_NUMBER: _ClassVar[int]
    CLIENT_ERROR_FIELD_NUMBER: _ClassVar[int]
    CALL_ACCEPTED_FIELD_NUMBER: _ClassVar[int]
    CALL_DECLINED_FIELD_NUMBER: _ClassVar[int]
    node: str
    epoch: int
    seq: int
    opus_frame: bytes
    ack_down_seq: int
    wake_score: float
    hang_up: bool
    client_error: str
    call_accepted: bool
    call_declined: bool
    def __init__(self, node: _Optional[str] = ..., epoch: _Optional[int] = ..., seq: _Optional[int] = ..., opus_frame: _Optional[bytes] = ..., ack_down_seq: _Optional[int] = ..., wake_score: _Optional[float] = ..., hang_up: _Optional[bool] = ..., client_error: _Optional[str] = ..., call_accepted: _Optional[bool] = ..., call_declined: _Optional[bool] = ...) -> None: ...

class HudState(_message.Message):
    __slots__ = ("phase", "user_text", "assistant_text", "status_text")
    PHASE_FIELD_NUMBER: _ClassVar[int]
    USER_TEXT_FIELD_NUMBER: _ClassVar[int]
    ASSISTANT_TEXT_FIELD_NUMBER: _ClassVar[int]
    STATUS_TEXT_FIELD_NUMBER: _ClassVar[int]
    phase: HudPhase
    user_text: str
    assistant_text: str
    status_text: str
    def __init__(self, phase: _Optional[_Union[HudPhase, str]] = ..., user_text: _Optional[str] = ..., assistant_text: _Optional[str] = ..., status_text: _Optional[str] = ...) -> None: ...

class AudioDown(_message.Message):
    __slots__ = ("node", "epoch", "seq", "opus_frame", "control", "hud")
    NODE_FIELD_NUMBER: _ClassVar[int]
    EPOCH_FIELD_NUMBER: _ClassVar[int]
    SEQ_FIELD_NUMBER: _ClassVar[int]
    OPUS_FRAME_FIELD_NUMBER: _ClassVar[int]
    CONTROL_FIELD_NUMBER: _ClassVar[int]
    HUD_FIELD_NUMBER: _ClassVar[int]
    node: str
    epoch: int
    seq: int
    opus_frame: bytes
    control: Control
    hud: HudState
    def __init__(self, node: _Optional[str] = ..., epoch: _Optional[int] = ..., seq: _Optional[int] = ..., opus_frame: _Optional[bytes] = ..., control: _Optional[_Union[Control, str]] = ..., hud: _Optional[_Union[HudState, _Mapping]] = ...) -> None: ...

class TelemetryEvent(_message.Message):
    __slots__ = ("name", "duration_ms", "ok", "attributes", "unix_ms")
    class AttributesEntry(_message.Message):
        __slots__ = ("key", "value")
        KEY_FIELD_NUMBER: _ClassVar[int]
        VALUE_FIELD_NUMBER: _ClassVar[int]
        key: str
        value: str
        def __init__(self, key: _Optional[str] = ..., value: _Optional[str] = ...) -> None: ...
    NAME_FIELD_NUMBER: _ClassVar[int]
    DURATION_MS_FIELD_NUMBER: _ClassVar[int]
    OK_FIELD_NUMBER: _ClassVar[int]
    ATTRIBUTES_FIELD_NUMBER: _ClassVar[int]
    UNIX_MS_FIELD_NUMBER: _ClassVar[int]
    name: str
    duration_ms: int
    ok: bool
    attributes: _containers.ScalarMap[str, str]
    unix_ms: int
    def __init__(self, name: _Optional[str] = ..., duration_ms: _Optional[int] = ..., ok: _Optional[bool] = ..., attributes: _Optional[_Mapping[str, str]] = ..., unix_ms: _Optional[int] = ...) -> None: ...

class BrainEvent(_message.Message):
    __slots__ = ("turn_id", "node", "user_text", "playback_finished", "interrupted", "played_text", "hang_up", "client_error", "traceparent", "telemetry_events")
    TURN_ID_FIELD_NUMBER: _ClassVar[int]
    NODE_FIELD_NUMBER: _ClassVar[int]
    USER_TEXT_FIELD_NUMBER: _ClassVar[int]
    PLAYBACK_FINISHED_FIELD_NUMBER: _ClassVar[int]
    INTERRUPTED_FIELD_NUMBER: _ClassVar[int]
    PLAYED_TEXT_FIELD_NUMBER: _ClassVar[int]
    HANG_UP_FIELD_NUMBER: _ClassVar[int]
    CLIENT_ERROR_FIELD_NUMBER: _ClassVar[int]
    TRACEPARENT_FIELD_NUMBER: _ClassVar[int]
    TELEMETRY_EVENTS_FIELD_NUMBER: _ClassVar[int]
    turn_id: str
    node: str
    user_text: str
    playback_finished: bool
    interrupted: bool
    played_text: str
    hang_up: bool
    client_error: str
    traceparent: str
    telemetry_events: _containers.RepeatedCompositeFieldContainer[TelemetryEvent]
    def __init__(self, turn_id: _Optional[str] = ..., node: _Optional[str] = ..., user_text: _Optional[str] = ..., playback_finished: _Optional[bool] = ..., interrupted: _Optional[bool] = ..., played_text: _Optional[str] = ..., hang_up: _Optional[bool] = ..., client_error: _Optional[str] = ..., traceparent: _Optional[str] = ..., telemetry_events: _Optional[_Iterable[_Union[TelemetryEvent, _Mapping]]] = ...) -> None: ...

class BrainCommand(_message.Message):
    __slots__ = ("turn_id", "node", "text", "stop_mic", "status_text", "end_call", "traceparent")
    TURN_ID_FIELD_NUMBER: _ClassVar[int]
    NODE_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    STOP_MIC_FIELD_NUMBER: _ClassVar[int]
    STATUS_TEXT_FIELD_NUMBER: _ClassVar[int]
    END_CALL_FIELD_NUMBER: _ClassVar[int]
    TRACEPARENT_FIELD_NUMBER: _ClassVar[int]
    turn_id: str
    node: str
    text: str
    stop_mic: bool
    status_text: str
    end_call: bool
    traceparent: str
    def __init__(self, turn_id: _Optional[str] = ..., node: _Optional[str] = ..., text: _Optional[str] = ..., stop_mic: _Optional[bool] = ..., status_text: _Optional[str] = ..., end_call: _Optional[bool] = ..., traceparent: _Optional[str] = ...) -> None: ...

class CallRequest(_message.Message):
    __slots__ = ("node", "prompt", "reason", "timeout_ms")
    NODE_FIELD_NUMBER: _ClassVar[int]
    PROMPT_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    TIMEOUT_MS_FIELD_NUMBER: _ClassVar[int]
    node: str
    prompt: str
    reason: str
    timeout_ms: int
    def __init__(self, node: _Optional[str] = ..., prompt: _Optional[str] = ..., reason: _Optional[str] = ..., timeout_ms: _Optional[int] = ...) -> None: ...

class CallResponse(_message.Message):
    __slots__ = ("outcome", "node")
    OUTCOME_FIELD_NUMBER: _ClassVar[int]
    NODE_FIELD_NUMBER: _ClassVar[int]
    outcome: CallOutcome
    node: str
    def __init__(self, outcome: _Optional[_Union[CallOutcome, str]] = ..., node: _Optional[str] = ...) -> None: ...

class ExtractVoiceprintRequest(_message.Message):
    __slots__ = ("audio", "mime_type", "node")
    AUDIO_FIELD_NUMBER: _ClassVar[int]
    MIME_TYPE_FIELD_NUMBER: _ClassVar[int]
    NODE_FIELD_NUMBER: _ClassVar[int]
    audio: bytes
    mime_type: str
    node: str
    def __init__(self, audio: _Optional[bytes] = ..., mime_type: _Optional[str] = ..., node: _Optional[str] = ...) -> None: ...

class ExtractVoiceprintResponse(_message.Message):
    __slots__ = ("embedding", "duration_ms")
    EMBEDDING_FIELD_NUMBER: _ClassVar[int]
    DURATION_MS_FIELD_NUMBER: _ClassVar[int]
    embedding: _containers.RepeatedScalarFieldContainer[float]
    duration_ms: int
    def __init__(self, embedding: _Optional[_Iterable[float]] = ..., duration_ms: _Optional[int] = ...) -> None: ...

class SetOwnerVoiceprintRequest(_message.Message):
    __slots__ = ("embedding", "threshold")
    EMBEDDING_FIELD_NUMBER: _ClassVar[int]
    THRESHOLD_FIELD_NUMBER: _ClassVar[int]
    embedding: _containers.RepeatedScalarFieldContainer[float]
    threshold: float
    def __init__(self, embedding: _Optional[_Iterable[float]] = ..., threshold: _Optional[float] = ...) -> None: ...

class SetOwnerVoiceprintResponse(_message.Message):
    __slots__ = ("active", "dim")
    ACTIVE_FIELD_NUMBER: _ClassVar[int]
    DIM_FIELD_NUMBER: _ClassVar[int]
    active: bool
    dim: int
    def __init__(self, active: _Optional[bool] = ..., dim: _Optional[int] = ...) -> None: ...
