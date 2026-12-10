import json
import os
import uuid

import pika
import pytest

from inference_engine.config import RabbitMQConfig
from inference_engine.messaging.messaging import RESULTS_EXCHANGE, RabbitMQClient
from inference_engine.messaging.results import create_completed_result


@pytest.mark.skipif(
    os.getenv("VISP_RABBITMQ_INTEGRATION_TEST") != "1",
    reason="RabbitMQ integration test is disabled",
)
def test_publish_inference_result() -> None:
    config = RabbitMQConfig(
        url=os.environ["VISP_RABBITMQ_URL"],
        model_id=str(uuid.uuid4()),
    )

    client = RabbitMQClient(config)
    test_channel = None
    routing_key = "test"
    queue_name = f"visp.inference.results.test.{uuid.uuid4()}"

    try:
        client.connect()

        assert client._connection is not None
        test_channel = client._connection.channel()

        test_channel.queue_declare(
            queue=queue_name,
            exclusive=True,
        )
        test_channel.queue_bind(
            exchange=RESULTS_EXCHANGE,
            queue=queue_name,
            routing_key=routing_key,
        )

        task_id = str(uuid.uuid4())
        result = create_completed_result(
            task_id=task_id,
            processing_duration_ns=1_500_000,
        )

        client.publish_result(result, routing_key=routing_key)

        method, properties, body = test_channel.basic_get(
            queue=queue_name,
            auto_ack=True,
        )

        assert method is not None
        assert properties is not None
        assert properties.correlation_id == task_id
        assert properties.content_type == "application/json"
        assert properties.delivery_mode == pika.DeliveryMode.Persistent

        payload = json.loads(body)

        assert payload["task_id"] == task_id
        assert payload["status"] == "completed"
        assert payload["processing_duration"] == 1_500_000
        assert payload["detections"] == []

    finally:
        if test_channel is not None and test_channel.is_open:
            test_channel.queue_delete(queue=queue_name)

        if client._consumer_channel is not None and client._consumer_channel.is_open:
            client._consumer_channel.queue_delete(
                queue=f"visp.inference.jobs.{config.model_id}"
            )

        client.close()
