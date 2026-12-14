from inference_engine.config import load_rmq_config
from inference_engine.messaging.messaging import RabbitMQClient


def test_connect_to_rabbitmq() -> None:
    client = RabbitMQClient(config=load_rmq_config())
    client.close()
