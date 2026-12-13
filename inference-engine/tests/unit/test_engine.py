from datetime import UTC
from io import BytesIO

from PIL import Image

from inference_engine.config import EngineConfig
from inference_engine.engine import InferenceEngine


def test_detect_returns_completed_result() -> None:
    config = EngineConfig(
        model_id="model-123",
        model_reference="test-model-reference",
    )

    image = Image.new("RGB", (100, 100))
    buffer = BytesIO()
    image.save(buffer, format="PNG")

    engine = InferenceEngine(config=config)
    result = engine.detect(
        task_id="task-123",
        image_bytes=buffer.getvalue(),
    )

    assert result.task_id == "task-123"
    assert result.status == "completed"
    assert result.detections == []
    assert result.processing_duration >= 0
    assert result.completed_at.tzinfo == UTC
