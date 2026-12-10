import threading

from inference_engine.config import load_rmq_config
from inference_engine.messaging.jobs import InferenceJob
from inference_engine.messaging.messaging import RabbitMQClient
from inference_engine.messaging.results import create_completed_result


def handle_job(rabbitmq: RabbitMQClient, job: InferenceJob, delivery_tag: int):
    result = create_completed_result(
        task_id=job.task_id,
        processing_duration_ns=0,
    )

    rabbitmq.publish_result(result)
    rabbitmq.acknowledge_job(delivery_tag)


def start_engine(rabbitmq: RabbitMQClient):
    def on_job(job: InferenceJob, delivery_tag: int):
        handle_job(rabbitmq, job, delivery_tag)

    rabbitmq.start_consuming(on_job)


def main():
    config = load_rmq_config()
    rabbitmq = RabbitMQClient(config)

    try:
        rabbitmq.connect()
        start_engine(rabbitmq)
        threading.Event().wait()
    finally:
        rabbitmq.close()


if __name__ == "__main__":
    main()
