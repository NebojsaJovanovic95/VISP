from pika import BlockingConnection, URLParameters

from inference_engine.config import RabbitMQConfig

JOBS_EXCHANGE = "visp.inference.jobs"
RESULTS_EXCHANGE = "visp.inference.results"
RESULTS_ROUTING_KEY = "inference.result"


class RabbitMQClient:
    def __init__(self, config: RabbitMQConfig) -> None:
        self._model_id = config.model_id
        self._connection = BlockingConnection(URLParameters(url=config.url))
        self._consumer_channel = self._connection.channel()
        self._publisher_channel = self._connection.channel()

        self._declare_job_queue()
        self._declare_results_exchange()

    def close(self) -> None:
        if self._connection.is_open:
            self._connection.close()

    def _declare_job_queue(self) -> None:
        queue_name = f"{JOBS_EXCHANGE}.{self._model_id}"
        self._consumer_channel.exchange_declare(
            exchange=JOBS_EXCHANGE,
            exchange_type="direct",
            durable=True,
        )
        self._consumer_channel.queue_declare(
            queue=queue_name,
            durable=True,
        )
        self._consumer_channel.queue_bind(
            queue=queue_name,
            exchange=JOBS_EXCHANGE,
            routing_key=self._model_id,
        )

    def _declare_results_exchange(self) -> None:
        self._publisher_channel.exchange_declare(
            exchange=RESULTS_EXCHANGE,
            exchange_type="direct",
            durable=True,
        )
