# Inference Messaging Contract

## 1. Overview

This document defines the message contracts exchanged between the VISP Server and the Inference Engine through RabbitMQ.

The Server publishes inference jobs for processing. The Inference Engine consumes those jobs, retrieves the referenced image from File Storage, executes the requested model, and publishes an inference result.

The Server is responsible for task creation, scheduling, and result persistence. The Inference Engine is responsible for executing inference and reporting its result.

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

### Behaviour

- The Server creates and persists the inference task before publishing the job.
- The `task_id` identifies the task throughout its lifecycle.
- The `model_id` identifies the requested model. Resolving this identifier to a model artifact is the responsibility of the Inference Engine implementation.
- The `image_reference` identifies the stored image. The Inference Engine retrieves the image directly from File Storage.
- The Inference Engine does not access the VISP database or Server API.

## 3. Inference Result

**Direction:** Inference Engine → VISP Server

An inference result reports the outcome of processing an inference job.

### Payload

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

### Fields

| Field | Type | Required | Description |
|---|---|---|---|
| `task_id` | string | Yes | Identifier of the inference task being reported. Must match the task ID of the original job. |
| `status` | string | Yes | Outcome status of the inference operation. |
| `completed_at` | string | Yes | Completion timestamp in RFC 3339 format, expressed in UTC. |
| `processing_duration` | integer | Yes | Elapsed inference processing time, expressed in nanoseconds. |
| `detections` | array | Yes | Collection of detections produced by inference. May be empty when no objects are detected. |

## Processing Duration

`processing_duration` represents the elapsed time spent processing the inference job.

- Type: integer
- Unit: nanoseconds
- Required: yes
- Example: `420000000` (420 milliseconds)

The duration is measured by the Inference Engine and represents the time spent executing the inference operation. It is not the message delivery time or the total time the task spent waiting in the queue.

The Go implementation uses `time.Duration`. The JSON representation is an integer number of nanoseconds.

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

## 4. Task Correlation

The `task_id` is the application-level identifier used to correlate inference jobs and results.

- The Server assigns the task ID when creating the persistent inference task.
- The Server includes the task ID in the inference job.
- The Inference Engine preserves the task ID when producing the result.
- The Server uses the returned task ID to identify and update the corresponding inference task.

The AMQP `CorrelationId` property is set to the same `task_id` on both the inference job and inference result messages.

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
| Queue | Model-specific queue |
| Routing key | `model_id` |

The VISP Server publishes inference jobs to the `visp.inference.jobs` exchange.

The routing key is the job's `model_id`. Each model has an associated queue bound to the exchange using its model identifier as the routing key.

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

The Inference Engine publishes results to the shared `visp.inference.results` exchange.

Results are routed to the shared result queue, which is consumed by the VISP Server.

The result is correlated to its original task using `task_id` and the AMQP `CorrelationId`.

The initial implementation may use a single Server instance to publish jobs and consume results. The topology does not require result delivery to remain tied to the Server instance that originally published a job.

### 5.3 Durability

The initial exchanges and queues are durable so that their definitions survive RabbitMQ broker restarts.

Message persistence and delivery acknowledgement behaviour are addressed by the messaging implementation.

## 6. Contract Boundaries

These contracts define the application-level JSON payloads and the initial RabbitMQ routing topology used between the Server and Inference Engine.

RabbitMQ delivery guarantees, acknowledgement and rejection behaviour, retry policies, and failure recovery are defined separately as part of the messaging implementation.

The contracts do not expose VISP database schemas to the Inference Engine. The Engine operates using the information provided in the job message and its access to File Storage.
