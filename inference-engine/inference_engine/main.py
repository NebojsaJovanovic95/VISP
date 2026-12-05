import threading

from inference_engine.config import load_config
from inference_engine.engine import start_engine
from inference_engine.messaging import RabbitMQClient


def main():
    config = load_config()
    rabbitmq = RabbitMQClient(config)

    try:
        rabbitmq.connect()
        start_engine(rabbitmq)
        threading.Event().wait()
    finally:
        rabbitmq.close()


if __name__ == "__main__":
    main()
