import logging

from pika import BasicProperties
from pika.adapters.blocking_connection import BlockingChannel
from pika.spec import Basic

from inference_engine.config import load_engine_config, load_rmq_config, load_s3_config
from inference_engine.engine import InferenceEngine
from inference_engine.messaging.jobs import decode_job
from inference_engine.messaging.messaging import RabbitMQClient
from inference_engine.s3_storage import S3Storage

logger = logging.getLogger(__name__)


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

        stage = "job decoding"

        try:
            job = decode_job(
                body=body,
                correlation_id=properties.correlation_id,
            )

            logger.info("Received inference job: task_id=%s", job.task_id)

            stage = "image retrieval"
            logger.info("Retrieving image: task_id=%s", job.task_id)
            image_bytes = self._s3.get_image(image_reference=job.image_reference)

            stage = "inference"
            logger.info("Starting inference: task_id=%s", job.task_id)
            result = self._engine.detect(
                task_id=job.task_id,
                image_bytes=image_bytes,
            )

            stage = "result publishing"
            logger.info("Publishing inference result: task_id=%s", job.task_id)
            self._messaging.publish(result=result)

        except Exception:
            logger.exception("Inference job failed during %s", stage)
            self._messaging.nack(delivery_tag=method.delivery_tag)
            return

        self._messaging.ack(delivery_tag=method.delivery_tag)
        logger.info("Acknowledged inference job: task_id=%s", job.task_id)

    def close(self) -> None:
        self._messaging.close()
