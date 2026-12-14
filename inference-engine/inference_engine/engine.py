from datetime import UTC, datetime
from io import BytesIO
from time import perf_counter_ns

from PIL import Image
from ultralytics import YOLO

from inference_engine.config import EngineConfig
from inference_engine.messaging.results import Detection, InferenceResult


class Model:
    def __init__(self, config: EngineConfig) -> None:
        self._model_id: str = config.model_id
        self._model = YOLO(config.model_reference)

    def detect(self, image: Image.Image) -> list[Detection]:
        print(f"{self._model_id} detecting ...")
        results = self._model(image, verbose=False)

        detections: list[Detection] = []

        for result in results:
            if result.boxes is None:
                continue

            image_width, image_height = image.size

            for box in result.boxes:
                class_id = int(box.cls.item())
                confidence = float(box.conf.item())
                x_min, y_min, x_max, y_max = box.xyxy[0].tolist()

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
