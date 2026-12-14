from inference_engine.application import InferenceApplication


def main() -> None:
    application = InferenceApplication()

    try:
        application.run()
    except KeyboardInterrupt:
        print("Shutdown signal received")
    finally:
        application.close()


if __name__ == "__main__":
    main()
