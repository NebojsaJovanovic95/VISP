import threading
from collections.abc import Callable

import pika
from pika.adapters.blocking_connection import BlockingChannel, BlockingConnection

from inference_engine.config import Config
from inference_engine.jobs import InferenceJob, decode_job
from inference_engine.results import InferenceResult, encode_result

JOBS_EXCHANGE = "visp.inference.jobs"
RESULTS_EXCHANGE = "visp.inference.results"
RESULTS_ROUTING_KEY = "inference.result"


class RabbitMQClient:
    def __init__(self, config: Config) -> None:
        self._config: Config = config
        self._connection: BlockingConnection | None = None
        self._consumer_channel: BlockingChannel | None = None
        self._publisher_channel: BlockingChannel | None = None
        self._consumer_tag: str | None = None

        self._publisher_condition = threading.Condition()
        self._pending_publish_tags: set[int] = set()
        self._publisher_nacks: set[int] = set()
        self._publisher_returns: set[str] = set()

    def connect(self) -> None:
        parameters = pika.URLParameters(self._config.rabbitmq_url)
        self._connection = BlockingConnection(parameters)

        self._consumer_channel = self._connection.channel()
        self._publisher_channel = self._connection.channel()

        self._declare_job_queue()
        self._declare_results_exchange()

        self._publisher_channel.confirm_delivery(
            ack_nack_callback=self._on_publisher_confirmation
        )
        self._publisher_channel.add_on_return_callback(self._on_publisher_return)

    def _on_publisher_confirmation(self, method_frame: pika.frame.Method) -> None:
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
        channel: BlockingChannel,
        method: pika.spec.Basic.Return,
        properties: pika.BasicProperties,
        body: bytes,
    ) -> None:
        task_id = properties.correlation_id

        if task_id is None:
            return

        with self._publisher_condition:
            self._publisher_returns.add(task_id)
            self._publisher_condition.notify_all()

    def _declare_job_queue(self) -> None:
        assert self._consumer_channel is not None
        channel = self._consumer_channel

        channel.exchange_declare(
            exchange=JOBS_EXCHANGE,
            exchange_type="direct",
            durable=True,
        )

        queue_name = f"{JOBS_EXCHANGE}.{self._config.model_id}"

        channel.queue_declare(queue=queue_name, durable=True)
        channel.queue_bind(
            exchange=JOBS_EXCHANGE,
            queue=queue_name,
            routing_key=self._config.model_id,
        )

    def _declare_results_exchange(self) -> None:
        assert self._publisher_channel is not None

        self._publisher_channel.exchange_declare(
            exchange=RESULTS_EXCHANGE,
            exchange_type="direct",
            durable=True,
        )

    def acknowledge_job(self, delivery_tag: int) -> None:
        assert self._consumer_channel is not None
        self._consumer_channel.basic_ack(delivery_tag=delivery_tag)

    def publish_result(
        self,
        result: InferenceResult,
        timeout: float = 30,
        routing_key: str = RESULTS_ROUTING_KEY,
    ) -> None:
        assert self._publisher_channel is not None
        channel = self._publisher_channel

        task_id = result.task_id

        with self._publisher_condition:
            self._publisher_returns.discard(task_id)

            delivery_tag = channel.next_publish_seq_no
            self._publisher_nacks.discard(delivery_tag)
            self._pending_publish_tags.add(delivery_tag)

        try:
            channel.basic_publish(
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
        assert self._consumer_channel is not None

        if self._consumer_tag is not None:
            raise RuntimeError("Job consumer is already running")

        queue_name = f"{JOBS_EXCHANGE}.{self._config.model_id}"

        def on_message(
            channel: BlockingChannel,
            method: pika.spec.Basic.Deliver,
            properties: pika.BasicProperties,
            body: bytes,
        ) -> None:
            correlation_id = properties.correlation_id

            if correlation_id is None:
                raise ValueError("Inference job is missing its correlation ID")

            job = decode_job(
                body,
                correlation_id,
                self._config.model_id,
            )

            if job.model_id != self._config.model_id:
                raise ValueError(
                    f"Job model_id {job.model_id!r} does not match "
                    f"configured model_id {self._config.model_id!r}"
                )

            on_job(job, method.delivery_tag)

        self._consumer_tag = self._consumer_channel.basic_consume(
            queue=queue_name,
            on_message_callback=on_message,
            auto_ack=False,
        )

    def stop_consuming(self) -> None:
        if self._consumer_tag is None:
            return

        assert self._consumer_channel is not None
        self._consumer_channel.basic_cancel(self._consumer_tag)
        self._consumer_tag = None

    def close(self) -> None:
        if self._connection is not None and self._connection.is_open:
            self._connection.close()
