from pika import BasicProperties
from pika.adapters.blocking_connection import BlockingChannel
from pika.spec import Basic

from inference_engine.config import load_engine_config, load_rmq_config, load_s3_config
from inference_engine.engine import InferenceEngine
from inference_engine.messaging.jobs import decode_job
from inference_engine.messaging.messaging import RabbitMQClient
from inference_engine.s3_storage import S3Storage


class InferenceApplication:
    def __init__(self) -> None:
        self._messaging = RabbitMQClient(config=load_rmq_config())
        self._s3 = S3Storage(config=load_s3_config())
        self._engine = InferenceEngine(config=load_engine_config())

    def run(self) -> None:
        self._messaging.consume(self._on_job)
        self._messaging.start_consuming()

    def _on_job(
        self,
        channel: BlockingChannel,
        method: Basic.Deliver,
        properties: BasicProperties,
        body: bytes,
    ) -> None:
        if method.delivery_tag is None:
            raise RuntimeError("Missing delivery tag")
        job = decode_job(
            body=body,
            correlation_id=properties.correlation_id,
        )
        image_bytes = self._s3.get_image(image_reference=job.image_reference)
        result = self._engine.detect(task_id=job.task_id, image_bytes=image_bytes)
        self._messaging.publish(result=result)
        self._messaging.ack(delivery_tag=method.delivery_tag)

    def close(self) -> None:
        self._messaging.close()
