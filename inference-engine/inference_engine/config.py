import os
from dataclasses import dataclass


@dataclass(frozen=True)
class Config:
    rabbitmq_url: str
    s3_endpoint: str
    s3_region: str
    s3_bucket: str
    s3_access_key: str
    s3_secret_key: str
    model_id: str
    model_reference: str


@dataclass(frozen=True)
class RabbitMQConfig:
    url: str
    model_id: str


@dataclass(frozen=True)
class S3Config:
    s3_endpoint: str
    s3_region: str
    s3_bucket: str
    s3_access_key: str
    s3_secret_key: str


@dataclass(frozen=True)
class EngineConfig:
    model_id: str
    model_reference: str


def _required_env(name: str) -> str:
    value = os.getenv(name)
    if not value:
        raise ValueError(f"Required environment variable is missing: {name}")
    return value


def load_config() -> Config:
    return Config(
        rabbitmq_url=_required_env("VISP_RABBITMQ_URL"),
        s3_endpoint=_required_env("S3_ENDPOINT"),
        s3_region=_required_env("S3_REGION"),
        s3_bucket=_required_env("S3_BUCKET"),
        s3_access_key=_required_env("S3_ACCESS_KEY"),
        s3_secret_key=_required_env("S3_SECRET_KEY"),
        model_id=_required_env("TEST_MODEL_ID"),
        model_reference=_required_env("MODEL_REFERENCE"),
    )


def load_rmq_config() -> RabbitMQConfig:
    return RabbitMQConfig(
        url=_required_env("VISP_RABBITMQ_URL"),
        model_id=_required_env("TEST_MODEL_ID"),
    )


def load_s3_config() -> S3Config:
    return S3Config(
        s3_endpoint=_required_env("S3_ENDPOINT"),
        s3_region=_required_env("S3_REGION"),
        s3_bucket=_required_env("S3_BUCKET"),
        s3_access_key=_required_env("S3_ACCESS_KEY"),
        s3_secret_key=_required_env("S3_SECRET_KEY"),
    )


def load_engine_config() -> EngineConfig:
    return EngineConfig(
        model_id=_required_env("TEST_MODEL_ID"),
        model_reference=_required_env("MODEL_REFERENCE"),
    )
