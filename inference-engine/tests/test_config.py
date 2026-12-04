import pytest

from inference_engine.config import load_config


def test_load_config(monkeypatch):
    monkeypatch.setenv("VISP_RABBITMQ_URL", "amqp://guest:guest@localhost:5672/")
    monkeypatch.setenv("VISP_MODEL_ID", "test-model-id")

    config = load_config()

    assert config.rabbitmq_url == "amqp://guest:guest@localhost:5672/"
    assert config.model_id == "test-model-id"


def test_load_config_requires_rabbitmq_url(monkeypatch):
    monkeypatch.delenv("VISP_RABBITMQ_URL", raising=False)
    monkeypatch.setenv("VISP_MODEL_ID", "test-model-id")

    with pytest.raises(ValueError, match="VISP_RABBITMQ_URL is required"):
        load_config()


def test_load_config_requires_model_id(monkeypatch):
    monkeypatch.setenv("VISP_RABBITMQ_URL", "amqp://guest:guest@localhost:5672/")
    monkeypatch.delenv("VISP_MODEL_ID", raising=False)

    with pytest.raises(ValueError, match="VISP_MODEL_ID is required"):
        load_config()
