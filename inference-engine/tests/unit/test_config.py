import pytest
from pytest import MonkeyPatch

from inference_engine.config import (
    load_engine_config,
    load_rmq_config,
    load_s3_config,
)


def test_load_rmq_config(monkeypatch: MonkeyPatch) -> None:
    monkeypatch.setenv("VISP_RABBITMQ_URL", "amqp://guest:guest@localhost:5672/")
    monkeypatch.setenv("TEST_MODEL_ID", "test-model-id")

    config = load_rmq_config()

    assert config.url == "amqp://guest:guest@localhost:5672/"
    assert config.model_id == "test-model-id"


def test_load_s3_config(monkeypatch: MonkeyPatch) -> None:
    monkeypatch.setenv("S3_ENDPOINT", "http://localhost:8333")
    monkeypatch.setenv("S3_REGION", "us-east-1")
    monkeypatch.setenv("S3_BUCKET", "visp")
    monkeypatch.setenv("S3_ACCESS_KEY", "test-access-key")
    monkeypatch.setenv("S3_SECRET_KEY", "test-secret-key")

    config = load_s3_config()

    assert config.s3_endpoint == "http://localhost:8333"
    assert config.s3_region == "us-east-1"
    assert config.s3_bucket == "visp"
    assert config.s3_access_key == "test-access-key"
    assert config.s3_secret_key == "test-secret-key"


def test_load_engine_config(monkeypatch: MonkeyPatch) -> None:
    monkeypatch.setenv("TEST_MODEL_ID", "test-model-id")
    monkeypatch.setenv("MODEL_REFERENCE", "test-model-reference")

    config = load_engine_config()

    assert config.model_id == "test-model-id"
    assert config.model_reference == "test-model-reference"


@pytest.mark.parametrize(
    "variable",
    ["VISP_RABBITMQ_URL", "TEST_MODEL_ID"],
)
def test_load_rmq_config_requires_environment_variables(
    monkeypatch: MonkeyPatch,
    variable: str,
) -> None:
    monkeypatch.setenv("VISP_RABBITMQ_URL", "amqp://guest:guest@localhost:5672/")
    monkeypatch.setenv("TEST_MODEL_ID", "test-model-id")
    monkeypatch.delenv(variable)

    with pytest.raises(
        ValueError,
        match=f"Required environment variable is missing: {variable}",
    ):
        load_rmq_config()


@pytest.mark.parametrize(
    "variable",
    [
        "S3_ENDPOINT",
        "S3_REGION",
        "S3_BUCKET",
        "S3_ACCESS_KEY",
        "S3_SECRET_KEY",
    ],
)
def test_load_s3_config_requires_environment_variables(
    monkeypatch: MonkeyPatch,
    variable: str,
) -> None:
    monkeypatch.setenv("S3_ENDPOINT", "http://localhost:8333")
    monkeypatch.setenv("S3_REGION", "us-east-1")
    monkeypatch.setenv("S3_BUCKET", "visp")
    monkeypatch.setenv("S3_ACCESS_KEY", "test-access-key")
    monkeypatch.setenv("S3_SECRET_KEY", "test-secret-key")
    monkeypatch.delenv(variable)

    with pytest.raises(
        ValueError,
        match=f"Required environment variable is missing: {variable}",
    ):
        load_s3_config()


@pytest.mark.parametrize(
    "variable",
    ["TEST_MODEL_ID", "MODEL_REFERENCE"],
)
def test_load_engine_config_requires_environment_variables(
    monkeypatch: MonkeyPatch,
    variable: str,
) -> None:
    monkeypatch.setenv("TEST_MODEL_ID", "test-model-id")
    monkeypatch.setenv("MODEL_REFERENCE", "test-model-reference")
    monkeypatch.delenv(variable)

    with pytest.raises(
        ValueError,
        match=f"Required environment variable is missing: {variable}",
    ):
        load_engine_config()
