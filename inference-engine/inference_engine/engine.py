from inference_engine.messaging import RabbitMQClient
from inference_engine.results import create_completed_result


def handle_job(rabbitmq: RabbitMQClient, job, delivery_tag: int):
    result = create_completed_result(
        task_id=job.task_id,
        processing_duration_ns=0,
    )

    rabbitmq.publish_result(result)
    rabbitmq.acknowledge_job(delivery_tag)


def start_engine(rabbitmq: RabbitMQClient):
    def on_job(job, delivery_tag):
        handle_job(rabbitmq, job, delivery_tag)

    rabbitmq.start_consuming(on_job)
