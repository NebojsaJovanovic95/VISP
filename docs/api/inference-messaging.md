# Inference Messaging Contract

## 1. Overview

This document defines the message contracts exchanged between the VISP Server and the Inference Engine through RabbitMQ.

The Server publishes inference jobs for processing. The Inference Engine consumes those jobs, retrieves the referenced image from File Storage, executes the requested model, and publishes an inference result.

The Server is responsible for inference task creation, scheduling, job dispatch, and result persistence. The Inference Engine is responsible for executing inference and reporting its outcome.

Messages use JSON serialization.

## 2. Inference Job

**Direction:** VISP Server → Inference Engine

An inference job instructs the Inference Engine to execute a particular model against a stored image.

### Payload

```json
{
  "task_id": "task-123",
  "model_id": "model-456",
  "image_reference": "frames/image-789.png"
}
```

### Fields

| Field | Type | Required | Description |
|---|---|---|---|
| `task_id` | string | Yes | Unique identifier of the inference task created by the VISP Server. |
| `model_id` | string | Yes | Identifier of the model to execute. |
| `image_reference` | string | Yes | Reference to the image in File Storage. |

### AMQP Properties

| Property | Value | Description |
|---|---|---|
| `ContentType` | `application/json` | Identifies the message payload format. |
| `DeliveryMode` | Persistent | Requests persistent message delivery. |
| `CorrelationId` | `task_id` | Identifies the inference task associated with the message. |

The Server enables publisher confirmations and waits for broker confirmation before considering a job successfully published.

### Behaviour

- The Server creates and persists the inference task before publishing the job.
- The `task_id` identifies the task throughout its lifecycle.
- The `model_id` identifies the requested model. Resolving this identifier to a model artifact is the responsibility of the Inference Engine implementation.
- The `image_reference` identifies the stored image. The Inference Engine retrieves the image directly from File Storage.
- The Inference Engine does not access the VISP database or Server API.
- The Inference Engine must preserve the original `task_id` when reporting the result.

## 3. Inference Result

**Direction:** Inference Engine → VISP Server

An inference result reports the outcome of processing an inference job.

### Payload

A successful inference result:

```json
{
  "task_id": "task-123",
  "status": "completed",
  "completed_at": "2026-11-30T20:00:00Z",
  "processing_duration": 420000000,
  "detections": [
    {
      "class_id": 0,
      "class_name": "person",
      "confidence": 0.96,
      "x_min": 0.12,
      "y_min": 0.18,
      "width": 0.35,
      "height": 0.82
    }
  ]
}
```

A failed inference result:

```json
{
  "task_id": "task-123",
  "status": "failed",
  "completed_at": "2026-11-30T20:00:00Z",
  "processing_duration": 420000000,
  "detections": []
}
```

### Fields

| Field | Type | Required | Description |
|---|---|---|---|
| `task_id` | string | Yes | Identifier of the inference task being reported. Must match the original job's task ID. |
| `status` | string | Yes | Outcome of the inference operation. Supported values are `completed` and `failed`. |
| `completed_at` | string | Yes | Timestamp associated with completion of the inference operation, serialized using the Go `time.Time` JSON representation. |
| `processing_duration` | integer | Yes | Elapsed inference processing time, expressed in nanoseconds. |
| `detections` | array | Yes | Collection of detections produced by inference. May be empty. |

### Result Status

Only two result statuses are supported:

| Status | Description |
|---|---|
| `completed` | Inference execution completed successfully. The Server persists the result and its detections. |
| `failed` | Inference execution was unsuccessful. The Server marks the corresponding inference task as failed. |

These values describe the inference outcome. They are distinct from the Server's inference task lifecycle statuses.

### Processing Duration

`processing_duration` represents the elapsed time spent processing the inference job.

- Type: integer
- Unit: nanoseconds
- Required: yes
- Example: `420000000` (420 milliseconds)

The duration represents inference processing time, not message delivery time or the total time the task spent waiting in the queue.

The Go implementation uses `time.Duration`. Its JSON representation is an integer number of nanoseconds.

### Detection Object

Each entry in `detections` represents an object detected in the image.

| Field | Type | Required | Description |
|---|---|---|---|
| `class_id` | integer | Yes | Model-defined class identifier. |
| `class_name` | string | Yes | Human-readable class name. |
| `confidence` | number | Yes | Detection confidence, between 0 and 1. |
| `x_min` | number | Yes | Normalized horizontal coordinate of the bounding box's top-left corner. |
| `y_min` | number | Yes | Normalized vertical coordinate of the bounding box's top-left corner. |
| `width` | number | Yes | Normalized bounding box width. |
| `height` | number | Yes | Normalized bounding box height. |

Bounding box coordinates and dimensions are normalized relative to the image dimensions. The origin `(0, 0)` is the top-left corner of the image.

An empty `detections` array is valid and represents an inference operation that completed without detecting any objects.

### Failure Reason

A failed inference result may include an optional AMQP message header:

| Header | Type | Required | Description |
|---|---|---|---|
| `failure_reason` | string | No | Describes why inference failed. |

The failure reason is transmitted as an AMQP header, not as a field in the JSON payload.

If the header is absent or empty, the Server records the failure using the default reason `unspecified inference failure`.

## 4. Task Correlation

The `task_id` is the application-level identifier used to correlate inference jobs and results.

- The Server assigns the task ID when creating the persistent inference task.
- The Server includes the task ID in the inference job payload.
- The job's AMQP `CorrelationId` is set to the same task ID.
- The Inference Engine preserves the task ID when producing the result.
- The result's AMQP `CorrelationId` must match the task ID in its JSON payload.
- The Server validates that the result's `task_id` and AMQP `CorrelationId` are both present and match.

The task ID remains in the JSON payload as well as the AMQP message property.

A separate AMQP `MessageId` is not required for the initial implementation.

The Inference Engine must not generate a replacement task ID.

## 5. RabbitMQ Topology

The initial topology uses separate exchanges and queues for inference jobs and results.

### 5.1 Inference Job Routing

| Component | Name / Configuration |
|---|---|
| Exchange | `visp.inference.jobs` |
| Exchange type | Direct |
| Queue | `visp.inference.jobs.<model_id>` |
| Routing key | `model_id` |

The VISP Server publishes inference jobs to the `visp.inference.jobs` exchange.

The routing key is the job's `model_id`. Each model has an associated durable queue bound to the exchange using its model identifier as the routing key.

An Inference Engine consumes jobs from the queue associated with the model it is responsible for.

An Engine must not process jobs for other models.

Multiple Server instances can publish jobs to the same job exchange.

### 5.2 Inference Result Routing

| Component | Name / Configuration |
|---|---|
| Exchange | `visp.inference.results` |
| Exchange type | Direct |
| Queue | `visp.inference.results` |
| Routing key | `inference.result` |

The Inference Engine publishes results to the `visp.inference.results` exchange.

Results are routed to the shared result queue, which is consumed by the VISP Server.

The result is correlated to its original task using `task_id` and the AMQP `CorrelationId`.

The topology does not require result delivery to remain tied to the Server instance that originally published a job. The initial implementation uses a shared result queue.

### 5.3 Durability and Acknowledgements

The exchanges and queues are durable so their definitions survive RabbitMQ broker restarts.

Inference job messages are published as persistent messages.

The Server consumes inference results with automatic acknowledgement disabled. It acknowledges or rejects each result after handling it.

## 6. Result Handling

The Server validates incoming result messages before processing them.

### 6.1 Validation

The Server rejects a result without requeueing it when:

- The JSON payload cannot be decoded.
- The `task_id` is missing.
- The AMQP `CorrelationId` is missing.
- The `task_id` does not match the AMQP `CorrelationId`.
- The result status is unsupported.

Only `completed` and `failed` result statuses are supported.

### 6.2 Successful Results

For a result with status `completed`:

1. The Server persists the inference result and its detections.
2. The associated inference task is marked `completed`.
3. The Server acknowledges the RabbitMQ message after successful persistence.

An empty detections array is valid.

If a result for the same task has already been persisted, the Server treats it as a duplicate, logs it, and acknowledges the message.

### 6.3 Failed Results

For a result with status `failed`:

1. The Server reads the optional `failure_reason` header.
2. The Server logs the inference failure.
3. The associated inference task is marked `failed`.
4. The Server acknowledges the RabbitMQ message after the database update succeeds.

No inference result or detections are persisted for a failed result.

### 6.4 Processing Errors

If the Server cannot persist a successful result or update a failed task, it does not acknowledge the message.

The consumer exits with an error, allowing RabbitMQ to redeliver the unacknowledged message when the consumer channel or connection closes.

Invalid messages and unsupported statuses are rejected without requeueing.

The initial implementation does not include application-level retry or automatic recovery policies.

## 7. Contract Boundaries

This document defines the application-level JSON payloads, AMQP message properties, RabbitMQ routing topology, and result-handling behaviour exchanged between the VISP Server and Inference Engine.

The contract does not define:

- How the Inference Engine loads or manages model artifacts.
- How `model_id` is resolved to a model implementation.
- How images are downloaded, decoded, or prepared for inference.
- Which inference framework or hardware acceleration is used.
- How the inference operation itself is implemented.

These are responsibilities of the Inference Engine implementation.

The contract does not expose VISP database schemas to the Inference Engine. The Engine operates using the information provided in the job message and its access to File Storage.
