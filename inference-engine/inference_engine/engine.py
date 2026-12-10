from PIL import Image

from inference_engine.config import EngineConfig


class Model:
    def __init__(self, config: EngineConfig) -> None:
        self._model_id: str = config.model_id

        self._load(config.model_reference)

    def _load(self, reference: str) -> None:
        pass

    def predict(self, image: Image.Image):
        pass


class InferenceEngine:
    def __init__(self, config: EngineConfig) -> None:
        self._model = Model(config=config)
