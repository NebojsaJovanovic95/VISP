import threading
from collections.abc import Callable

import pika
from pika.adapters.thread_safe_connection import Channel, Connection

from inference_engine.config import RabbitMQConfig
from inference_engine.messaging.jobs import InferenceJob, decode_job
from inference_engine.messaging.results import InferenceResult, encode_result

JOBS_EXCHANGE = "visp.inference.jobs"
RESULTS_EXCHANGE = "visp.inference.results"
RESULTS_ROUTING_KEY = "inference.result"


class RabbitMQClient:
    def __init__(self, config: RabbitMQConfig) -> None:
        self._config = config
        self._connection: Connection | None = None
        self._consumer_channel: Channel | None = None
        self._publisher_channel: Channel | None = None
        self._consumer_tag: str | None = None

        self._publisher_condition = threading.Condition()
        self._pending_publish_tags: set[int] = set()
        self._publisher_nacks: set[int] = set()
        self._publisher_returns: set[str] = set()

    def connect(self) -> None:
        parameters = pika.URLParameters(self._config.url)
        self._connection = Connection(parameters)

        self._consumer_channel = self._connection.channel()
        self._publisher_channel = self._connection.channel()

        self._declare_job_queue()
        self._declare_results_exchange()

        self._publisher_channel.confirm_delivery(  # pyright: ignore[reportUnknownMemberType]
            ack_nack_callback=self._on_publisher_confirmation
        )
        self._publisher_channel.add_on_return_callback(self._on_publisher_return)  # pyright: ignore[reportUnknownMemberType]

    def _on_publisher_confirmation(
        self,
        method_frame: pika.frame.Method[pika.spec.Basic.Ack | pika.spec.Basic.Nack],
    ) -> None:
        method = method_frame.method
        delivery_tag = method.delivery_tag

        with self._publisher_condition:
            if method.multiple:
                tags = {
                    tag for tag in self._pending_publish_tags if tag <= delivery_tag
                }
            else:
                tags = {delivery_tag} & self._pending_publish_tags

            self._pending_publish_tags.difference_update(tags)

            if isinstance(method, pika.spec.Basic.Nack):
                self._publisher_nacks.update(tags)

            self._publisher_condition.notify_all()

    def _on_publisher_return(
        self,
        channel: Channel,
        method: pika.spec.Basic.Return,
        properties: pika.BasicProperties,
        body: bytes,
    ) -> None:
        task_id = properties.correlation_id
        if not isinstance(task_id, str):
            raise ValueError("Missing or invalid correlation_id")

        with self._publisher_condition:
            self._publisher_returns.add(task_id)
            self._publisher_condition.notify_all()

    def _declare_job_queue(self) -> None:
        channel = self._consumer_channel
        assert channel is not None

        channel.exchange_declare(  # pyright: ignore[reportUnknownMemberType]
            exchange=JOBS_EXCHANGE,
            exchange_type="direct",
            durable=True,
        )

        queue_name = f"{JOBS_EXCHANGE}.{self._config.model_id}"

        channel.queue_declare(queue=queue_name, durable=True)  # pyright: ignore[reportUnknownMemberType]
        channel.queue_bind(  # pyright: ignore[reportUnknownMemberType]
            exchange=JOBS_EXCHANGE,
            queue=queue_name,
            routing_key=self._config.model_id,
        )

    def _declare_results_exchange(self) -> None:
        channel = self._publisher_channel
        assert channel is not None

        channel.exchange_declare(  # pyright: ignore[reportUnknownMemberType]
            exchange=RESULTS_EXCHANGE,
            exchange_type="direct",
            durable=True,
        )

    def acknowledge_job(self, delivery_tag: int) -> None:
        channel = self._consumer_channel
        assert channel is not None

        channel.basic_ack(delivery_tag=delivery_tag)

    def publish_result(
        self,
        result: InferenceResult,
        timeout: float = 30,
        routing_key: str = RESULTS_ROUTING_KEY,
    ) -> None:
        channel = self._publisher_channel
        assert channel is not None

        task_id = result.task_id

        with self._publisher_condition:
            if task_id in self._publisher_returns:
                self._publisher_returns.remove(task_id)

            delivery_tag = channel.next_publish_seq_no
            assert delivery_tag is not None

            self._pending_publish_tags.add(delivery_tag)

        try:
            channel.basic_publish(  # pyright: ignore[reportUnknownMemberType]
                exchange=RESULTS_EXCHANGE,
                routing_key=routing_key,
                body=encode_result(result),
                properties=pika.BasicProperties(
                    content_type="application/json",
                    delivery_mode=pika.DeliveryMode.Persistent,
                    correlation_id=task_id,
                ),
                mandatory=True,
            )
        except Exception:
            with self._publisher_condition:
                self._pending_publish_tags.discard(delivery_tag)
            raise

        with self._publisher_condition:
            confirmed = self._publisher_condition.wait_for(
                lambda: (
                    delivery_tag not in self._pending_publish_tags
                    or task_id in self._publisher_returns
                ),
                timeout=timeout,
            )

            if not confirmed:
                raise TimeoutError(
                    f"Timed out waiting for result publication confirmation: {task_id}"
                )

            if task_id in self._publisher_returns:
                self._publisher_returns.remove(task_id)
                raise RuntimeError(f"RabbitMQ returned unroutable result: {task_id}")

            if delivery_tag in self._publisher_nacks:
                self._publisher_nacks.remove(delivery_tag)
                raise RuntimeError(
                    f"RabbitMQ negatively acknowledged result: {task_id}"
                )

    def start_consuming(
        self,
        on_job: Callable[[InferenceJob, int], None],
    ) -> None:
        channel = self._consumer_channel
        assert channel is not None

        if self._consumer_tag is not None:
            raise RuntimeError("Job consumer is already running")

        queue_name = f"{JOBS_EXCHANGE}.{self._config.model_id}"

        def on_message(
            channel: Channel,
            method: pika.spec.Basic.Deliver,
            properties: pika.BasicProperties,
            body: bytes,
        ) -> None:
            correlation_id = properties.correlation_id
            if correlation_id is not None and not isinstance(correlation_id, str):
                raise ValueError("Invalid correlation_id: expected a string")

            job = decode_job(body, correlation_id, self._config.model_id)

            if job.model_id != self._config.model_id:
                raise ValueError(
                    f"Job model_id {job.model_id!r} does not match "
                    f"configured model_id {self._config.model_id!r}"
                )

            delivery_tag = method.delivery_tag
            if delivery_tag is None:
                raise ValueError("Missing delivery tag")

            on_job(job, delivery_tag)

        self._consumer_tag = channel.basic_consume(  # pyright: ignore[reportUnknownMemberType]
            queue=queue_name,
            on_message_callback=on_message,
            auto_ack=False,
        )

    def stop_consuming(self) -> None:
        channel = self._consumer_channel
        assert channel is not None

        if self._consumer_tag is not None:
            channel.basic_cancel(self._consumer_tag)  # pyright: ignore[reportUnknownMemberType]
            self._consumer_tag = None

    def close(self) -> None:
        if self._connection is not None and self._connection.is_open:
            self._connection.close()
