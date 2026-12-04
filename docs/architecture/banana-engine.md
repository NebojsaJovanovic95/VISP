# VISP Banana Engine — Messaging Contract and Implementation Guide

**Status:** Temporary integration component for Milestone 6H  
**Language:** Python  
**Purpose:** Verify the RabbitMQ integration between VISP Server and an independent Inference Engine process before implementing the real Inference Engine in M7.

## 1. Purpose and boundaries

The Banana Engine is a minimal Python process that implements the existing VISP inference messaging contract.

It demonstrates that:

1. VISP Server can publish inference jobs to RabbitMQ.
2. An independent Python process can consume those jobs.
3. The Python process can publish inference results.
4. VISP Server can consume and persist those results.

The Banana Engine returns a deterministic successful result containing zero detections. It does not perform actual inference.

### What it must do

- Connect to RabbitMQ.
- Consume jobs for its configured model ID.
- Decode and validate job messages.
- Construct a valid inference result.
- Publish the result to RabbitMQ.
- Wait for publisher confirmation.
- Acknowledge the original job only after successful result publication.

### What it must not do

- Connect to PostgreSQL.
- Call the VISP Server API.
- Retrieve images from SeaweedFS or any other object storage.
- Load or manage detection models.
- Decode or process images.
- Perform computer vision or inference.
- Implement retry scheduling or automatic recovery.

The `image_reference` is part of the job contract, but the Banana Engine does not use it.

The Banana Engine must be an independent process. It communicates with VISP Server exclusively through RabbitMQ.

## 2. Configuration

The process requires two configuration values.

| Setting | Environment variable | Purpose |
|---|---|---|
| RabbitMQ URL | `VISP_RABBITMQ_URL` | Connection URL for the RabbitMQ broker |
| Model ID | `VISP_MODEL_ID` | Identifies the model queue this Engine instance consumes |

`VISP_MODEL_ID` must match the model ID used by VISP Server when creating inference jobs.

The RabbitMQ URL must point to the same broker used by VISP Server.

The process should fail during startup if either required setting is missing or invalid.

## 3. RabbitMQ topology

RabbitMQ is the communication layer between VISP Server and the Engine.

### 3.1 Inference jobs

| Property | Value |
|---|---|
| Exchange | `visp.inference.jobs` |
| Exchange type | `direct` |
| Durable | `true` |
| Queue naming pattern | `visp.inference.jobs.<model_id>` |
| Routing key | `<model_id>` |
| Queue durable | `true` |

The Engine must declare its model-specific queue and bind it to the jobs exchange using its configured model ID as the routing key.

For example, if the configured model ID is `MODEL_UUID`, the queue is:

`visp.inference.jobs.MODEL_UUID`

The queue name and routing key must use the actual model ID supplied in configuration, not the literal example value.

### 3.2 Inference results

| Property | Value |
|---|---|
| Exchange | `visp.inference.results` |
| Exchange type | `direct` |
| Durable | `true` |
| Queue | `visp.inference.results` |
| Queue durable | `true` |
| Routing key | `inference.result` |

The Engine publishes results to the results exchange using the `inference.result` routing key.

The Server consumes results from the results queue.

## 4. Job message contract

### 4.1 Message properties

Job messages use these AMQP properties:

| Property | Required value |
|---|---|
| Content type | `application/json` |
| Delivery mode | Persistent |
| Correlation ID | Equal to the JSON `task_id` |

The Engine should use the AMQP correlation ID to verify that it matches the `task_id` in the message body.

### 4.2 JSON structure

A job message has the following structure:

```json
{
  "task_id": "INFERENCE_TASK_UUID",
  "model_id": "MODEL_UUID",
  "image_reference": "frames/IMAGE_UUID.png"
}
```

| Field | Type | Description |
|---|---|---|
| `task_id` | string | Unique identifier of the inference task |
| `model_id` | string | Identifier of the model selected for this task |
| `image_reference` | string | Object-storage reference for the image to be processed |

All three fields are required.

The Banana Engine must decode the message and validate that the required fields are present and non-empty. It should also verify that the message's `model_id` matches its configured model ID.

The Engine does not need to access the object identified by `image_reference`.

## 5. Result message contract

### 5.1 Message properties

The Engine publishes inference results with these AMQP properties:

| Property | Required value |
|---|---|
| Content type | `application/json` |
| Delivery mode | Persistent |
| Correlation ID | Equal to the result's `task_id` |
| Routing key | `inference.result` |

The result must be published to the `visp.inference.results` exchange.

### 5.2 JSON structure

A successful result has the following structure:

```json
{
  "task_id": "INFERENCE_TASK_UUID",
  "status": "completed",
  "completed_at": "2026-12-04T15:00:00.000000000Z",
  "processing_duration": 250000000,
  "detections": []
}
```

| Field | Type | Description |
|---|---|---|
| `task_id` | string | ID of the inference task being completed |
| `status` | string | Result status: `completed` or `failed` |
| `completed_at` | string | UTC timestamp in RFC 3339 format |
| `processing_duration` | integer | Processing duration in nanoseconds |
| `detections` | array | Detection results; an empty array is valid |

**Important serialization details:**

- `completed_at` must be an ISO 8601/RFC 3339 UTC timestamp. The example uses nanosecond precision.
- `processing_duration` is an integer representing nanoseconds, matching Go's `time.Duration` JSON representation.
- Do not send a duration string such as `"250ms"` or `"0.25s"`.
- `detections` must be an array, including when no objects were detected.

### 5.3 Detection structure

Each detection has this structure:

```json
{
  "class_id": 0,
  "class_name": "person",
  "confidence": 0.95,
  "x_min": 0.1,
  "y_min": 0.2,
  "width": 0.3,
  "height": 0.4
}
```

| Field | Type | Description |
|---|---|---|
| `class_id` | integer | Numeric class identifier |
| `class_name` | string | Class label |
| `confidence` | number | Detection confidence |
| `x_min` | number | Normalized left coordinate |
| `y_min` | number | Normalized top coordinate |
| `width` | number | Normalized bounding-box width |
| `height` | number | Normalized bounding-box height |

Bounding-box coordinates and dimensions use normalized image coordinates rather than pixel coordinates.

The Banana Engine's normal successful response contains an empty `detections` array. It does not need to generate example detections.

## 6. Result status and failure information

The result `status` communicates whether inference completed successfully.

| Status | Meaning |
|---|---|
| `completed` | Inference completed successfully |
| `failed` | Inference did not complete successfully |

For a failed result, the Engine may provide an optional AMQP message header:

| Header | Type | Description |
|---|---|---|
| `failure_reason` | string | Human-readable explanation of the failure |

`failure_reason` is an AMQP header, not a JSON field.

The Server uses this header when logging a failed inference task. It marks the corresponding task as `failed`.

The Banana Engine's normal integration-test path should publish a `completed` result with zero detections. Implementing additional failure simulation is not required for the initial Banana Engine.

## 7. Message acknowledgement and delivery

The Engine must not acknowledge a job immediately after consuming it.

The required sequence is:

1. Receive the job.
2. Decode and validate the job.
3. Construct the inference result.
4. Publish the result to the results exchange.
5. Wait for RabbitMQ publisher confirmation.
6. Acknowledge the original job.

<CodeBlock language="mermaid" editable={false}>flowchart TD
    A["Consume inference job"] --> B["Decode and validate job"]
    B --> C["Construct result"]
    C --> D["Publish result"]
    D --> E{"Publisher confirmation?"}
    E -->|Confirmed| F["ACK original job"]
    E -->|Not confirmed / publish error| G["Do not ACK"]
    G --> H["Close consumer channel"]
    H --> I["RabbitMQ can redeliver job"]</CodeBlock>

### 7.1 Why acknowledgement happens after publication

Acknowledging the job before publishing its result could cause the job to be permanently removed from the queue even though the Server never received its result.

Waiting for publisher confirmation ensures that the Engine acknowledges a job only after RabbitMQ confirms successful publication of the corresponding result.

### 7.2 Publication failure

If the result cannot be successfully published:

- Do not acknowledge the original job.
- Close the consumer channel when necessary to release the unacknowledged delivery.
- RabbitMQ can then redeliver the job.

The Banana Engine does not implement its own retry queue, retry counter, retry interval, or recovery scheduler.

### 7.3 Possible duplicate results

A result may have been published and confirmed even if the subsequent acknowledgement of the original job is lost.

In that situation, RabbitMQ may redeliver the job and the Engine may publish the result again.

This is acceptable for this integration. VISP Server already handles duplicate inference results using the task ID and acknowledges duplicates without persisting a second result.

The Banana Engine does not need to implement distributed exactly-once processing.

## 8. Expected Banana Engine behavior

For every valid job received, the normal integration-test implementation should:

1. Read `task_id`, `model_id`, and `image_reference`.
2. Verify that the job's model ID matches its configured model ID.
3. Record a start time.
4. Construct a successful result:
   - `task_id` copied from the job.
   - `status` set to `completed`.
   - `completed_at` set to the current UTC time.
   - `processing_duration` set to the elapsed duration in nanoseconds.
   - `detections` set to an empty array.
5. Publish the result with the required AMQP properties.
6. Wait for publisher confirmation.
7. Acknowledge the original job.

The Engine should log enough information to follow the workflow, including the task ID when a job is received and when its result is published.

## 9. Process lifecycle

The Banana Engine is a standalone process.

It should:

- Establish a RabbitMQ connection during startup.
- Declare the required queue and binding.
- Enable publisher confirmations for result publishing.
- Start consuming jobs.
- Remain running while jobs are being processed.
- Close its RabbitMQ resources on shutdown.

It must not require the VISP Server process to import, launch, or manage it.

The Server and Engine should be started independently.

## 10. End-to-end verification

The Banana Engine is complete when the following workflow succeeds:

1. Start PostgreSQL, SeaweedFS, and RabbitMQ.
2. Start VISP Server.
3. Start Camera Acquisition.
4. Start the Banana Engine with the correct RabbitMQ URL and model ID.
5. Submit or acquire an image for a camera with an active CameraSubscription.
6. Verify that the Server stores the image and creates an inference task.
7. Verify that the Server publishes a job to the correct model-specific queue.
8. Verify that the Banana Engine consumes the job.
9. Verify that the Banana Engine publishes a valid completed result.
10. Verify that the Server consumes the result.
11. Verify that the inference result is persisted in PostgreSQL and the task status becomes `completed`.
12. Verify that the result contains zero detections and is accepted as successful.

The test must demonstrate that the Python Engine and Go Server communicate through RabbitMQ as separate processes.

## 11. Explicit non-goals

The following belong to the real Inference Engine or future work, not the Banana Engine:

- S3-compatible image retrieval.
- Image decoding and preprocessing.
- Model loading and inference.
- Detection post-processing.
- GPU support.
- Multiple model implementations.
- Production model configuration.
- Retry policy and automatic recovery.
- Performance optimization.
- Engine health API or Server-to-Engine HTTP communication.

## 12. Relationship to M7

The Banana Engine is a temporary integration harness.

Once M6H integration verification is complete, the Banana Engine has served its purpose. M7 will implement the real Python Inference Engine using the same messaging contract.

The real Engine will replace the deterministic result generation with image retrieval, model loading, image processing, and inference. The RabbitMQ message contract remains the boundary between the Engine and VISP Server.
