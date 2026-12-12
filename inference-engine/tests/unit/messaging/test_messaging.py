from unittest.mock import Mock, patch

from inference_engine.config import RabbitMQConfig
from inference_engine.messaging.messaging import (
    JOBS_EXCHANGE,
    RESULTS_EXCHANGE,
    RabbitMQClient,
)


def test_connection_establishes_connection_and_channels() -> None:
    config = RabbitMQConfig(
        url="amqp://guest:guest@localhost:5672/",
        model_id="model-123",
    )

    connection = Mock()
    connection.channel.side_effect = [Mock(), Mock()]

    with patch(
        "inference_engine.messaging.messaging.BlockingConnection",
        return_value=connection,
    ) as blocking_connection:
        RabbitMQClient(config)

    blocking_connection.assert_called_once()
    connection.channel.assert_any_call()
    assert connection.channel.call_count == 2


def test_connection_declares_job_queue_and_results_exchange() -> None:
    config = RabbitMQConfig(
        url="amqp://guest:guest@localhost:5672/",
        model_id="model-123",
    )

    connection = Mock()
    consumer_channel = Mock()
    publisher_channel = Mock()
    connection.channel.side_effect = [consumer_channel, publisher_channel]

    with patch(
        "inference_engine.messaging.messaging.BlockingConnection",
        return_value=connection,
    ):
        RabbitMQClient(config)

    consumer_channel.exchange_declare.assert_called_once_with(
        exchange=JOBS_EXCHANGE,
        exchange_type="direct",
        durable=True,
    )
    consumer_channel.queue_declare.assert_called_once_with(
        queue=f"{JOBS_EXCHANGE}.model-123",
        durable=True,
    )
    consumer_channel.queue_bind.assert_called_once_with(
        exchange=JOBS_EXCHANGE,
        queue=f"{JOBS_EXCHANGE}.model-123",
        routing_key="model-123",
    )
    publisher_channel.exchange_declare.assert_called_once_with(
        exchange=RESULTS_EXCHANGE,
        exchange_type="direct",
        durable=True,
    )


def test_connection_enables_publisher_confirms() -> None:
    config = RabbitMQConfig(
        url="amqp://guest:guest@localhost:5672/",
        model_id="model-123",
    )

    connection = Mock()
    consumer_channel = Mock()
    publisher_channel = Mock()
    connection.channel.side_effect = [consumer_channel, publisher_channel]

    with patch(
        "inference_engine.messaging.messaging.BlockingConnection",
        return_value=connection,
    ):
        RabbitMQClient(config)

    publisher_channel.confirm_delivery.assert_called_once_with()


def test_acknowledge_job() -> None:
    config = RabbitMQConfig(
        url="amqp://guest:guest@localhost:5672/",
        model_id="model-123",
    )

    connection = Mock()
    consumer_channel = Mock()
    publisher_channel = Mock()
    connection.channel.side_effect = [consumer_channel, publisher_channel]

    with patch(
        "inference_engine.messaging.messaging.BlockingConnection",
        return_value=connection,
    ):
        client = RabbitMQClient(config)
        client.ack(delivery_tag=42)

    consumer_channel.basic_ack.assert_called_once_with(delivery_tag=42)
