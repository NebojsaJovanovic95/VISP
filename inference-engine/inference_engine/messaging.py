import pika, threading
from collections.abc import Callable

from inference_engine.config import Config
from inference_engine.jobs import InferenceJob, decode_job


JOBS_EXCHANGE = "visp.inference.jobs"
RESULTS_EXCHANGE = "visp.inference.results"
RESULTS_ROUTING_KEY = "inference.result"


class RabbitMQClient:
    def __init__(self, config: Config):
        self._config = config
        self._connection = None
        self._consumer_channel = None
        self._publisher_channel = None
        self._consumer_tag = None

        self._publisher_condition = threading.Condition()
        self._pending_publish_tags = set()
        self._publisher_nacks = set()
        self._publisher_returns = set()

    def connect(self):
        parameters = pika.URLParameters(self._config.rabbitmq_url)
        self._connection = pika.Connection(parameters)

        self._consumer_channel = self._connection.channel()
        self._publisher_channel = self._connection.channel()

        self._declare_job_queue()
        self._declare_results_exchange()

        self._publisher_channel.confirm_delivery(
            ack_nack_callback=self._on_publisher_confirmation
        )

    def _on_publisher_confirmation(self, method_frame):
        if isinstance(method_frame.method, pika.spec.Basic.Ack):
            return

        raise RuntimeError(
            f"RabbitMQ negatively acknowledged a message: "
            f"{method_frame.method}"
        )

    def _declare_job_queue(self):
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

    def _declare_results_exchange(self):
        self._publisher_channel.exchange_declare(
            exchange=RESULTS_EXCHANGE,
            exchange_type="direct",
            durable=True,
        )

    def start_consuming(
        self,
        on_job: Callable[[InferenceJob, int], None],
    ):
        if self._consumer_tag is not None:
            raise RuntimeError("Job consumer is already running")

        queue_name = f"{JOBS_EXCHANGE}.{self._config.model_id}"

        def on_message(channel, method, properties, body):
            job = decode_job(body, properties.correlation_id, self._config.model_id)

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

    def stop_consuming(self):
        if self._consumer_tag is not None:
            self._consumer_channel.basic_cancel(self._consumer_tag)
            self._consumer_tag = None

    def close(self):
        if self._connection is not None and self._connection.is_open:
            self._connection.close()
