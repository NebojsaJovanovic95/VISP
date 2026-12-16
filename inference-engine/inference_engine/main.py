import logging

from inference_engine.application import InferenceApplication


def main() -> None:
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)s %(name)s: %(message)s",
    )

    logger = logging.getLogger(__name__)
    logger.info("Starting VISP Inference Engine")

    application = InferenceApplication()
    logger.info("Inference application initialized")

    try:
        application.run()
    except KeyboardInterrupt:
        logger.info("Shutdown signal received")
    finally:
        application.close()
        logger.info("VISP Inference Engine stopped")


if __name__ == "__main__":
    main()
