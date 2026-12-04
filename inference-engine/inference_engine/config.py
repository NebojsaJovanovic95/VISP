import os
from dataclasses import dataclass


@dataclass(frozen=True)
class Config:
    rabbitmq_url: str
    model_id: str


def load_config() -> Config:
    rabbitmq_url = os.getenv("VISP_RABBITMQ_URL")
    model_id = os.getenv("VISP_MODEL_ID")

    if not rabbitmq_url:
        raise ValueError("VISP_RABBITMQ_URL is required")

    if not model_id:
        raise ValueError("VISP_MODEL_ID is required")

    return Config(
        rabbitmq_url=rabbitmq_url,
        model_id=model_id,
    )
