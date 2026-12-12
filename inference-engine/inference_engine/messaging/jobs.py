import json
from dataclasses import dataclass
from typing import cast


@dataclass(frozen=True)
class InferenceJob:
    task_id: str
    model_id: str
    image_reference: str


def decode_job(
    body: bytes,
    correlation_id: str | bytes | None,
    expected_model_id: str,
) -> InferenceJob:
    try:
        payload = json.loads(body)
    except (json.JSONDecodeError, UnicodeDecodeError) as exc:
        raise ValueError("Invalid inference job JSON") from exc

    if not isinstance(payload, dict):
        raise ValueError("Inference job must be a JSON object")

    payload = cast(dict[str, object], payload)

    task_id = payload.get("task_id")
    model_id = payload.get("model_id")
    image_reference = payload.get("image_reference")

    if not isinstance(task_id, str) or not task_id.strip():
        raise ValueError("task_id is required")

    if not isinstance(model_id, str) or not model_id.strip():
        raise ValueError("model_id is required")

    if model_id != expected_model_id:
        raise ValueError(
            f"Job model_id '{model_id}' does not match "
            f"configured model_id '{expected_model_id}'"
        )

    if not isinstance(image_reference, str) or not image_reference.strip():
        raise ValueError("image_reference is required")

    if correlation_id != task_id:
        raise ValueError("Correlation ID must match task_id")

    return InferenceJob(
        task_id=task_id,
        model_id=model_id,
        image_reference=image_reference,
    )
