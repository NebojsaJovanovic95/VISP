from pika import BasicProperties
from pika.adapters.blocking_connection import BlockingChannel
from pika.spec import Basic

from inference_engine.config import load_rmq_config
from inference_engine.messaging.jobs import decode_job
from inference_engine.messaging.messaging import RabbitMQClient


class InferenceApplication:
    def __init__(self) -> None:
        self._model_id = ""
        self._rabbit = RabbitMQClient(config=load_rmq_config())
        self._rabbit.start_consuming()

    def _on_job(
        self,
        channel: BlockingChannel,
        method: Basic.Deliver,
        properties: BasicProperties,
        body: bytes,
    ) -> None:
        _ = decode_job(
            body=body,
            correlation_id=properties.correlation_id,
            expected_model_id=self._model_id,
        )

        pass
