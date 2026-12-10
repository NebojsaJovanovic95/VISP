import json
from datetime import UTC, datetime

from inference_engine.messaging.results import (
    Detection,
    InferenceResult,
    create_completed_result,
    encode_result,
)


def test_create_completed_result() -> None:
    result = create_completed_result(
        task_id="task-123",
        processing_duration_ns=1_000_000,
    )

    assert result.task_id == "task-123"
    assert result.status == "completed"
    assert result.completed_at.tzinfo == UTC
    assert result.processing_duration == 1_000_000
    assert result.detections == []


def test_encode_result() -> None:
    completed_at = datetime(2026, 12, 10, 12, 0, 0, tzinfo=UTC)

    result = InferenceResult(
        task_id="task-123",
        status="completed",
        completed_at=completed_at,
        processing_duration=1_000_000,
        detections=[],
    )

    payload = json.loads(encode_result(result))

    assert payload == {
        "task_id": "task-123",
        "status": "completed",
        "completed_at": "2026-12-10T12:00:00Z",
        "processing_duration": 1_000_000,
        "detections": [],
    }


def test_encode_result_includes_detections() -> None:
    detection = Detection(
        class_id=0,
        class_name="person",
        confidence=0.95,
        x_min=0.1,
        y_min=0.2,
        width=0.3,
        height=0.4,
    )

    result = InferenceResult(
        task_id="task-123",
        status="completed",
        completed_at=datetime(2026, 12, 10, 12, 0, 0, tzinfo=UTC),
        processing_duration=1_000_000,
        detections=[detection],
    )

    payload = json.loads(encode_result(result))

    assert payload["detections"] == [
        {
            "class_id": 0,
            "class_name": "person",
            "confidence": 0.95,
            "x_min": 0.1,
            "y_min": 0.2,
            "width": 0.3,
            "height": 0.4,
        }
    ]
