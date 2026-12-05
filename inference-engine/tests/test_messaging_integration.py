import os
import uuid

import pytest

from inference_engine.config import Config
from inference_engine.messaging import RabbitMQClient


@pytest.mark.skipif(
    os.getenv("VISP_RABBITMQ_INTEGRATION_TEST") != "1",
    reason="RabbitMQ integration test is disabled",
)
def test_rabbitmq_connection_and_topology():
    config = Config(
        rabbitmq_url=os.environ["VISP_RABBITMQ_URL"],
        model_id=str(uuid.uuid4()),
    )

    client = RabbitMQClient(config)

    try:
        client.connect()

        assert client._connection.is_open
        assert client._consumer_channel.is_open
        assert client._publisher_channel.is_open
    finally:
        if (
            client._consumer_channel is not None
            and client._consumer_channel.is_open
        ):
            client._consumer_channel.queue_delete(
                queue=f"visp.inference.jobs.{config.model_id}"
            )

        client.close()
