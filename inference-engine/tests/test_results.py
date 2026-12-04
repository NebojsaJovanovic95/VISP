import json
from datetime import datetime, timezone

from inference_engine.results import (
    InferenceResult,
    create_completed_result,
    encode_result,
)


def test_create_completed_result():
    result = create_completed_result(
        task_id="task-123",
        processing_duration_ns=1500000,
    )

    assert result.task_id == "task-123"
    assert result.status == "completed"
    assert result.completed_at.tzinfo == timezone.utc
    assert result.processing_duration == 1500000
    assert result.detections == []


def test_encode_result():
    result = InferenceResult(
        task_id="task-123",
        status="completed",
        completed_at=datetime(
            2026, 12, 4, 15, 30, 0, tzinfo=timezone.utc
        ),
        processing_duration=1500000,
        detections=[],
    )

    payload = json.loads(encode_result(result))

    assert payload == {
        "task_id": "task-123",
        "status": "completed",
        "completed_at": "2026-12-04T15:30:00Z",
        "processing_duration": 1500000,
        "detections": [],
    }


def test_encode_result_includes_detection_fields():
    from inference_engine.results import Detection

    result = InferenceResult(
        task_id="task-123",
        status="completed",
        completed_at=datetime.now(timezone.utc),
        processing_duration=1500000,
        detections=[
            Detection(
                class_id=0,
                class_name="person",
                confidence=0.95,
                x_min=0.1,
                y_min=0.2,
                width=0.3,
                height=0.4,
            )
        ],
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
