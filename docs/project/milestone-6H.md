## 6H — End-to-End Integration Verification

**Objective:** Verify the complete image-triggered inference workflow using the implemented VISP Server and a separate, temporary Python Banana Engine process.

The Banana Engine is a deterministic integration harness. It verifies that the Server and an independent inference process can exchange jobs and results through RabbitMQ using the agreed messaging contract. It is not the production Inference Engine and does not perform computer vision.

### Scope

The integration environment includes:

- PostgreSQL
- SeaweedFS (S3-compatible object storage)
- RabbitMQ
- VISP Server
- Camera Acquisition
- Banana Engine (Python process)

### Implementation

Create a minimal Python process that:

1. Connects to RabbitMQ.
2. Consumes inference jobs from the queue associated with its configured `model_id`.
3. Decodes and validates the job message.
4. Publishes a deterministic successful inference result with zero detections.
5. Waits for publisher confirmation before acknowledging the original job.

The Banana Engine must follow the messaging contract in `docs/.../banana-inference-engine.md`. It must run independently of the Go Server.

The Banana Engine does not retrieve images from SeaweedFS, load models, perform image processing, or run inference. It receives the `image_reference` as part of the job contract but does not use it.

### Integration verification

Verify the following:

**Infrastructure and process integration**
- RabbitMQ connectivity and message exchange work.
- The Server and Banana Engine run as separate processes.
- The Engine consumes jobs from the correct model-specific queue.
- The Engine publishes results to the configured results exchange and routing key.
- Job and result messages carry the expected correlation ID and message properties.

**Image reception and scheduling**
- A successfully received image is stored in object storage and its metadata is persisted in PostgreSQL.
- Image reception triggers Server-side scheduling; Camera Acquisition does not make subscription or model scheduling decisions.
- Different CameraSubscriptions can use different inference intervals.
- The scheduler selects the latest eligible image.
- Stale images are not dispatched when a maximum image age is configured.
- One image can produce tasks for multiple CameraSubscriptions.
- Duplicate tasks for the same image and CameraSubscription are prevented.

**Job dispatch and result processing**
- The Server creates an inference task and dispatches its job through RabbitMQ.
- The job contains `task_id`, `model_id`, and `image_reference`.
- The Banana Engine consumes the job and publishes a valid result.
- The Server consumes the result and persists the inference result and detections in PostgreSQL.
- A successful task transitions through `pending`, `submitted`, and `completed`.
- A result with zero detections is accepted as a valid completed result.
- The original job is acknowledged by the Banana Engine only after the result publication is confirmed.
- Duplicate results are handled according to the Server's existing idempotency behavior.

### Explicit exclusions

This milestone does not verify or implement:

- Actual image retrieval by the Engine from SeaweedFS.
- Model loading or computer vision inference.
- Production model selection or model-specific inference behavior beyond queue routing by `model_id`.
- Retry policy, automatic task recovery, or retry scheduling.
- Historical inference-result API functionality, which belongs to the historical retrieval milestone.

### Completion criteria

M6 is complete when the end-to-end workflow has been demonstrated with the Server and Banana Engine running independently, and the resulting inference task and result are correctly represented in PostgreSQL.

The Banana Engine is temporary. It proves the integration contract and is not a substitute for the real Inference Engine planned for M7.
