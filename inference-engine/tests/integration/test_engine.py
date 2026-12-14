from pathlib import Path
from uuid import uuid4

from inference_engine.config import load_engine_config
from inference_engine.engine import InferenceEngine


def test_engine_inference() -> None:
    project_root = Path(__file__).resolve().parents[3]
    image_path = project_root / "data" / "frames" / "test-image.png"

    image_bytes = image_path.read_bytes()

    engine = InferenceEngine(config=load_engine_config())

    result = engine.detect(
        task_id=str(uuid4()),
        image_bytes=image_bytes,
    )

    assert result.status == "completed"
    assert result.completed_at is not None
    assert result.processing_duration > 0
    assert isinstance(result.detections, list)

    for detection in result.detections:
        assert 0 <= detection.confidence <= 1
        assert 0 <= detection.x_min <= 1
        assert 0 <= detection.y_min <= 1
        assert 0 <= detection.width <= 1
        assert 0 <= detection.height <= 1
