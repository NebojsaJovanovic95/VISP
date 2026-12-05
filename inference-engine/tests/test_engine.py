from unittest.mock import Mock, patch

import pytest

from inference_engine.engine import handle_job, start_engine
from inference_engine.jobs import InferenceJob


def test_handle_job_publishes_result_then_acknowledges():
    rabbitmq = Mock()
    job = InferenceJob(
        task_id="task-123",
        model_id="model-123",
        image_reference="frames/image-123.png",
    )

    handle_job(rabbitmq, job, delivery_tag=42)

    rabbitmq.publish_result.assert_called_once()
    rabbitmq.acknowledge_job.assert_called_once_with(42)

    result = rabbitmq.publish_result.call_args.args[0]

    assert result.task_id == job.task_id
    assert result.status == "completed"
    assert result.processing_duration == 0
    assert result.detections == []


def test_handle_job_does_not_acknowledge_when_publish_fails():
    rabbitmq = Mock()
    rabbitmq.publish_result.side_effect = RuntimeError("Publish failed")

    job = InferenceJob(
        task_id="task-123",
        model_id="model-123",
        image_reference="frames/image-123.png",
    )

    with pytest.raises(RuntimeError, match="Publish failed"):
        handle_job(rabbitmq, job, delivery_tag=42)

    rabbitmq.publish_result.assert_called_once()
    rabbitmq.acknowledge_job.assert_not_called()


def test_start_engine_registers_job_handler():
    rabbitmq = Mock()

    start_engine(rabbitmq)

    rabbitmq.start_consuming.assert_called_once()

    callback = rabbitmq.start_consuming.call_args.args[0]

    job = InferenceJob(
        task_id="task-123",
        model_id="model-123",
        image_reference="frames/image-123.png",
    )

    with patch("inference_engine.engine.handle_job") as mock_handle_job:
        callback(job, 42)

    mock_handle_job.assert_called_once_with(rabbitmq, job, 42)
