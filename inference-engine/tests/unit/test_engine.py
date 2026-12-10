from datetime import UTC, datetime
from unittest.mock import Mock, patch

from PIL import Image

from inference_engine.config import EngineConfig
from inference_engine.engine import InferenceEngine, Model


def test_model_detect_returns_empty_detections() -> None:
    config = EngineConfig(
        model_id="model-123",
        model_reference="test-model-reference",
    )
    model = Model(config=config)
    image = Image.new("RGB", (100, 100))

    detections = model.detect(image=image)

    assert detections == []


def test_inference_engine_detect_returns_result() -> None:
    config = EngineConfig(
        model_id="model-123",
        model_reference="test-model-reference",
    )
    image = Image.new("RGB", (100, 100))
    model = Mock(spec=Model)
    model.detect.return_value = []

    with patch("inference_engine.engine.Model", return_value=model):
        engine = InferenceEngine(config=config)

    result = engine.detect(task_id="task-123", image=image)

    model.detect.assert_called_once_with(image=image)

    assert result.task_id == "task-123"
    assert result.status == "completed"
    assert isinstance(result.completed_at, datetime)
    assert result.completed_at.tzinfo == UTC
    assert result.processing_duration >= 0
    assert result.detections == []
