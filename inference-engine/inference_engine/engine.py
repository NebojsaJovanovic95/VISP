import logging
from datetime import UTC, datetime
from io import BytesIO
from time import perf_counter_ns

from PIL import Image
from ultralytics import YOLO
from ultralytics.engine.results import Results

from inference_engine.config import EngineConfig
from inference_engine.messaging.results import Detection, InferenceResult

logger = logging.getLogger(__name__)


class Model:
    def __init__(self, config: EngineConfig) -> None:
        self._model_id: str = config.model_id
        self._model = YOLO(config.model_reference)
        logger.info(
            "Loaded model %s from %s",
            self._model_id,
            config.model_reference,
        )

    def detect(self, image: Image.Image) -> list[Detection]:
        results = self._model.predict(  # pyright: ignore[reportUnknownMemberType]
            image,
            verbose=False,
            stream=False,
        )

        detections: list[Detection] = []

        for result in results:
            if not isinstance(result, Results):
                continue
            if result.boxes is None:
                continue

            image_width, image_height = image.size

            for box in result.boxes:
                class_id = int(box.cls.item())
                confidence = float(box.conf.item())

                coordinates = box.xyxy[0]
                x_min: float = float(coordinates[0].item())
                y_min: float = float(coordinates[1].item())
                x_max: float = float(coordinates[2].item())
                y_max: float = float(coordinates[3].item())

                detections.append(
                    Detection(
                        class_id=class_id,
                        class_name=result.names[class_id],
                        confidence=confidence,
                        x_min=x_min / image_width,
                        y_min=y_min / image_height,
                        width=(x_max - x_min) / image_width,
                        height=(y_max - y_min) / image_height,
                    )
                )

        return detections


class InferenceEngine:
    def __init__(self, config: EngineConfig) -> None:
        self._model = Model(config=config)

    def detect(self, task_id: str, image_bytes: bytes) -> InferenceResult:
        logger.info("Starting inference for task %s", task_id)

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
