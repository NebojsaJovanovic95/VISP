import json

import pytest

from inference_engine.messaging.jobs import InferenceJob, decode_job

TASK_ID = "task-123"
MODEL_ID = "model-456"
IMAGE_REFERENCE = "frames/image-789.png"


def valid_job() -> dict[str, object]:
    return {
        "task_id": TASK_ID,
        "model_id": MODEL_ID,
        "image_reference": IMAGE_REFERENCE,
    }


def test_decode_job() -> None:
    body = json.dumps(valid_job()).encode()

    job = decode_job(body, TASK_ID, MODEL_ID)

    assert job == InferenceJob(
        task_id=TASK_ID,
        model_id=MODEL_ID,
        image_reference=IMAGE_REFERENCE,
    )


@pytest.mark.parametrize(
    ("field", "value"),
    [
        ("task_id", ""),
        ("model_id", ""),
        ("image_reference", ""),
        ("task_id", None),
        ("model_id", None),
        ("image_reference", None),
        ("task_id", 123),
        ("model_id", 123),
        ("image_reference", 123),
    ],
)
def test_decode_job_rejects_invalid_fields(
    field: str,
    value: object,
) -> None:
    payload = valid_job()
    payload[field] = value

    with pytest.raises(ValueError):
        decode_job(json.dumps(payload).encode(), TASK_ID, MODEL_ID)


@pytest.mark.parametrize(
    "body",
    [
        b"not json",
        b"\xff",
        b"[]",
        b'"string"',
        b"null",
        b"123",
    ],
)
def test_decode_job_rejects_invalid_json_or_structure(body: bytes) -> None:
    with pytest.raises(ValueError):
        decode_job(body, TASK_ID, MODEL_ID)


def test_decode_job_rejects_missing_fields() -> None:
    with pytest.raises(ValueError, match="task_id is required"):
        decode_job(
            b'{"model_id":"model-456","image_reference":"frames/image.png"}',
            TASK_ID,
            MODEL_ID,
        )


def test_decode_job_rejects_mismatched_correlation_id() -> None:
    body = json.dumps(valid_job()).encode()

    with pytest.raises(ValueError, match="Correlation ID must match task_id"):
        decode_job(body, "another-task-id", MODEL_ID)


def test_decode_job_rejects_wrong_model_id() -> None:
    body = json.dumps(valid_job()).encode()

    with pytest.raises(ValueError, match="does not match"):
        decode_job(body, TASK_ID, "another-model")
