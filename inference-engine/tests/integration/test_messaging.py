import json
from uuid import uuid4

from pika import BasicProperties, BlockingConnection, DeliveryMode, URLParameters
from pika.adapters.blocking_connection import BlockingChannel
from pika.spec import Basic

from inference_engine.config import RabbitMQConfig, load_rmq_config
from inference_engine.messaging.jobs import decode_job
from inference_engine.messaging.messaging import (
    JOBS_EXCHANGE,
    RESULTS_EXCHANGE,
    RESULTS_ROUTING_KEY,
    RabbitMQClient,
)
from inference_engine.messaging.results import create_completed_result


def test_consume_job_publish_result_and_acknowledge() -> None:
    base_config = load_rmq_config()
    model_id = f"integration-test-{uuid4()}"

    config = RabbitMQConfig(
        url=base_config.url,
        model_id=model_id,
    )

    job_queue = f"{JOBS_EXCHANGE}.{model_id}"
    task_id = str(uuid4())

    messaging = RabbitMQClient(config=config)
    observer_connection = BlockingConnection(URLParameters(url=config.url))
    observer_channel = observer_connection.channel()

    result_queue = observer_channel.queue_declare(
        queue="",
        exclusive=True,
    ).method.queue

    assert isinstance(result_queue, str)

    observer_channel.queue_bind(
        queue=result_queue,
        exchange=RESULTS_EXCHANGE,
        routing_key=RESULTS_ROUTING_KEY,
    )

    try:
        job_body = json.dumps(
            {
                "task_id": task_id,
                "model_id": model_id,
                "image_reference": "test-image.png",
            }
        ).encode("utf-8")

        observer_channel.basic_publish(
            exchange=JOBS_EXCHANGE,
            routing_key=model_id,
            body=job_body,
            properties=BasicProperties(
                content_type="application/json",
                delivery_mode=DeliveryMode.Persistent,
                correlation_id=task_id,
            ),
        )

        def on_job(
            channel: BlockingChannel,
            method: Basic.Deliver,
            properties: BasicProperties,
            body: bytes,
        ) -> None:
            assert method.delivery_tag is not None

            job = decode_job(
                body=body,
                correlation_id=properties.correlation_id,
            )

            result = create_completed_result(
                task_id=job.task_id,
                processing_duration_ns=0,
            )

            messaging.publish(result=result)
            messaging.ack(delivery_tag=method.delivery_tag)
            channel.stop_consuming()

        messaging.consume(callback=on_job)
        messaging.start_consuming()

        response = observer_channel.basic_get(queue=result_queue)

        assert response is not None

        method, properties, body = response

        assert method is not None
        assert properties is not None
        assert body is not None

        result = json.loads(body)

        assert result["task_id"] == task_id
        assert result["status"] == "completed"
        assert properties.correlation_id == task_id

        method, properties, body = observer_channel.basic_get(queue=job_queue)

        assert method is None
        assert properties is None
        assert body is None

        observer_channel.basic_ack(delivery_tag=method.delivery_tag)

    finally:
        messaging.close()
        observer_channel.queue_delete(queue=job_queue)
        observer_connection.close()
