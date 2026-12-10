import json
import os
import threading
import uuid

import pytest
from pika import BasicProperties

from inference_engine.config import RabbitMQConfig
from inference_engine.messaging.jobs import InferenceJob
from inference_engine.messaging.messaging import JOBS_EXCHANGE, RabbitMQClient


@pytest.mark.skipif(
    os.getenv("VISP_RABBITMQ_INTEGRATION_TEST") != "1",
    reason="RabbitMQ integration test is disabled",
)
def test_consume_inference_job() -> None:
    model_id = str(uuid.uuid4())
    task_id = str(uuid.uuid4())

    config = RabbitMQConfig(
        url=os.environ["VISP_RABBITMQ_URL"],
        model_id=model_id,
    )

    client = RabbitMQClient(config)
    received = threading.Event()
    received_jobs: list[tuple[InferenceJob, int]] = []

    def on_job(job: InferenceJob, delivery_tag: int) -> None:
        received_jobs.append((job, delivery_tag))
        received.set()

    try:
        client.connect()
        client.start_consuming(on_job)

        payload = {
            "task_id": task_id,
            "model_id": model_id,
            "image_reference": "frames/test-image.png",
        }

        assert client._publisher_channel is not None
        client._publisher_channel.basic_publish(
            exchange=JOBS_EXCHANGE,
            routing_key=model_id,
            body=json.dumps(payload).encode(),
            properties=BasicProperties(
                correlation_id=task_id,
                delivery_mode=2,
                content_type="application/json",
            ),
        )

        assert received.wait(timeout=5)
        job, delivery_tag = received_jobs[0]

        assert job == InferenceJob(
            task_id=task_id,
            model_id=model_id,
            image_reference="frames/test-image.png",
        )
        assert isinstance(delivery_tag, int)

    finally:
        if client._consumer_channel is not None and client._consumer_channel.is_open:
            client.stop_consuming()
            client._consumer_channel.queue_delete(queue=f"{JOBS_EXCHANGE}.{model_id}")

        client.close()
