import logging
from collections.abc import Callable

from pika import BasicProperties, BlockingConnection, DeliveryMode, URLParameters
from pika.adapters.blocking_connection import BlockingChannel
from pika.spec import Basic

from inference_engine.config import RabbitMQConfig
from inference_engine.messaging.results import InferenceResult, encode_result

logger = logging.getLogger(__name__)

JOBS_EXCHANGE = "visp.inference.jobs"
RESULTS_EXCHANGE = "visp.inference.results"
RESULTS_ROUTING_KEY = "inference.result"


class RabbitMQClient:
    def __init__(self, config: RabbitMQConfig) -> None:
        self._model_id = config.model_id
        self._queue_name = f"{JOBS_EXCHANGE}.{self._model_id}"
        self._connection = BlockingConnection(URLParameters(url=config.url))
        logger.info("Connected to RabbitMQ")

        self._consumer_channel = self._connection.channel()
        self._publisher_channel = self._connection.channel()
        self._publisher_channel.confirm_delivery()

        self._declare_job_queue()
        self._declare_results_exchange()

    def start_consuming(self) -> None:
        logger.info("Starting RabbitMQ consumer: queue=%s", self._queue_name)
        self._consumer_channel.start_consuming()

    def consume(
        self,
        callback: Callable[
            [
                BlockingChannel,
                Basic.Deliver,
                BasicProperties,
                bytes,
            ],
            None,
        ],
    ) -> None:
        self._consumer_channel.basic_consume(
            queue=self._queue_name,
            on_message_callback=callback,
        )
        logger.info("Registered RabbitMQ consumer: queue=%s", self._queue_name)

    def publish(
        self,
        result: InferenceResult,
        failure_reason: str | None = None,
    ) -> None:
        headers = (
            {"failure_reason": failure_reason} if failure_reason is not None else None
        )
        properties = BasicProperties(
            content_type="application/json",
            delivery_mode=DeliveryMode.Persistent,
            correlation_id=result.task_id,
            headers=headers,
        )
        self._publisher_channel.basic_publish(
            exchange=RESULTS_EXCHANGE,
            routing_key=RESULTS_ROUTING_KEY,
            body=encode_result(result=result),
            properties=properties,
        )
        logger.info("Published inference result: task_id=%s", result.task_id)

    def ack(self, delivery_tag: int) -> None:
        self._consumer_channel.basic_ack(delivery_tag=delivery_tag)
        logger.info("Acknowledged RabbitMQ message: delivery_tag=%s", delivery_tag)

    def nack(self, delivery_tag: int) -> None:
        self._consumer_channel.basic_nack(delivery_tag=delivery_tag, requeue=False)
        logger.info("Rejected RabbitMQ message: delivery_tag=%s", delivery_tag)

    def close(self) -> None:
        if self._connection.is_open:
            logger.info("Closing RabbitMQ connection")
            self._connection.close()
            logger.info("RabbitMQ connection closed")

    def _declare_job_queue(self) -> None:
        self._consumer_channel.exchange_declare(
            exchange=JOBS_EXCHANGE,
            exchange_type="direct",
            durable=True,
        )
        self._consumer_channel.queue_declare(
            queue=self._queue_name,
            durable=True,
        )
        self._consumer_channel.queue_bind(
            queue=self._queue_name,
            exchange=JOBS_EXCHANGE,
            routing_key=self._model_id,
        )
        logger.info("Declared RabbitMQ job queue: queue=%s", self._queue_name)

    def _declare_results_exchange(self) -> None:
        self._publisher_channel.exchange_declare(
            exchange=RESULTS_EXCHANGE,
            exchange_type="direct",
            durable=True,
        )
        logger.info("Declared RabbitMQ results exchange: exchange=%s", RESULTS_EXCHANGE)
