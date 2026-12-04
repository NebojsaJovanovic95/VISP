import json
from dataclasses import asdict, dataclass
from datetime import datetime, timezone


@dataclass(frozen=True)
class Detection:
    class_id: int
    class_name: str
    confidence: float
    x_min: float
    y_min: float
    width: float
    height: float


@dataclass(frozen=True)
class InferenceResult:
    task_id: str
    status: str
    completed_at: datetime
    processing_duration: int
    detections: list[Detection]


def create_completed_result(
    task_id: str,
    processing_duration_ns: int,
) -> InferenceResult:
    return InferenceResult(
        task_id=task_id,
        status="completed",
        completed_at=datetime.now(timezone.utc),
        processing_duration=processing_duration_ns,
        detections=[],
    )


def encode_result(result: InferenceResult) -> bytes:
    payload = asdict(result)
    payload["completed_at"] = (
        result.completed_at.isoformat().replace("+00:00", "Z")
    )

    return json.dumps(payload).encode("utf-8")
