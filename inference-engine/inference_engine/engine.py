from datetime import UTC, datetime
from io import BytesIO
from time import perf_counter_ns

from PIL import Image

from inference_engine.config import EngineConfig
from inference_engine.messaging.results import Detection, InferenceResult


class Model:
    def __init__(self, config: EngineConfig) -> None:
        self._model_id: str = config.model_id

        self._load(config.model_reference)

    def _load(self, reference: str) -> None:
        print(f"Loading {reference} ...")

    def detect(self, image: Image.Image) -> list[Detection]:
        print(f"{self._model_id} detecting ...")
        return []


class InferenceEngine:
    def __init__(self, config: EngineConfig) -> None:
        self._model = Model(config=config)

    def detect(self, task_id: str, image_bytes: bytes) -> InferenceResult:
        image = Image.open(BytesIO(image_bytes))
        started_at = perf_counter_ns()

        detections = self._model.detect(image=image)

        processing_duration = perf_counter_ns() - started_at

        return InferenceResult(
            task_id=task_id,
            status="completed",
            completed_at=datetime.now(UTC),
            processing_duration=processing_duration,
            detections=detections,
        )
