# Inference Engine Architecture

## 1. Terminology

The Inference Engine is an independent Python-based component within VISP.

The following terminology is used:

| Term | Definition |
|---|---|
| **Inference Application** | The top-level application responsible for initialization, lifecycle management, and coordination of inference processing. |
| **Inference Engine** | The component responsible for loading and operating the computer vision model and providing inference capability. |
| **Model** | The actual computer vision model loaded and operated by the Inference Engine. |
| **RabbitMQ Client** | Component responsible for RabbitMQ messaging and message acknowledgements. |
| **S3 Storage** | Component responsible for accessing Seaweed's S3-compatible File Storage. |

## 2. Architectural Decisions

1. The Inference Application owns and coordinates the Inference Engine, RabbitMQ Client, and S3 Storage.
2. The Inference Engine owns and operates the Model.
3. The Inference Engine is independent of RabbitMQ, S3 Storage, and the VISP Server.
4. The Inference Engine accepts image resources directly and returns inference results.
5. The Inference Engine must support independent development and testing using locally supplied images.
6. The Inference Application is responsible for retrieving images, invoking inference, publishing results, and managing message acknowledgements.
7. Configuration is supplied to the Inference Application, which provides each component with its relevant configuration.

## 3. Component Ownership

```python
class InferenceApplication:
    inference_engine: InferenceEngine
    rabbitmq: RabbitMQClient
    storage: S3Storage


class InferenceEngine:
    model: Model
```

## 4. Terminology Reference

The distinction between Inference Application and Inference Engine is conceptually aligned with ITU-T Y.3179, which distinguishes the higher-level ML application from the inference functionality providing model execution capability.

The specific component names and ownership structure are VISP architectural decisions, not prescribed Python implementation patterns.
