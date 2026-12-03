# VISP — Milestone 6 Development Handoff

**Last updated:** December 2, 2026  
**Current milestone:** Milestone 6 — Inference Workflow and Messaging  
**Current submilestone:** 6F — Inference Result Reception and Persistence

---

## 1. Overall Project Status

Milestones 1–5 are complete.

Within Milestone 6:

| Submilestone | Description | Status |
|---|---|---|
| 6A | RabbitMQ Foundation and Configuration | Complete |
| 6B | Messaging Contracts and Topology | Complete |
| 6C | Inference Task Database Operations | Complete |
| 6D | Inference Scheduling | Complete |
| 6E | Inference Job Dispatch | Complete |
| 6F | Inference Result Reception and Persistence | Next |
| 6G | Failure Handling and Recovery | Remaining |
| 6H | Inference Workflow Integration Testing | Remaining |

Milestone 6 has been substantial because it establishes the communication, scheduling, persistence, and lifecycle infrastructure needed by the independent Inference Engine.

The initial Python Inference Engine has not yet been implemented. Its implementation is Milestone 7.

## 2. Completed Work

### 2.1 Milestone 6A — RabbitMQ Foundation

Implemented:

- RabbitMQ configuration and environment variable validation.
- RabbitMQ client dependency.
- Connection initialization and cleanup.
- Server startup and shutdown integration.
- RabbitMQ connectivity verification.

### 2.2 Milestone 6B — Messaging Contracts and Topology

Implemented:

- Inference job message contract.
- Inference result message contract.
- Task correlation using `task_id`.
- Job and result exchanges.
- Job publisher.
- Result consumer.
- Message acknowledgement and rejection operations.
- RabbitMQ integration tests.

Inference job contract:

```json
{
  "task_id": "...",
  "model_id": "...",
  "image_reference": "frames/<image-id>.png"
}
```

Important distinction: `model_id` identifies the model. It is not interchangeable with `model_reference`, which is a separate property of the Model entity.

### 2.3 Milestone 6C — Inference Task Database Operations

Implemented:

- Inference task creation and retrieval.
- Task lifecycle status updates.
- Retry-count persistence.
- Inference result persistence.
- Detection persistence.
- Transactional result creation and task completion.
- Rollback on persistence failures.
- Database tests.

Task lifecycle:

| Status | Meaning |
|---|---|
| `pending` | Task created and awaiting dispatch |
| `submitted` | Job successfully published to RabbitMQ |
| `completed` | Result successfully persisted |
| `failed` | Task reached terminal failure |

Task lifecycle status is distinct from the status reported by the Inference Engine in its result.

`CreateInferenceResultAndCompleteTask` performs result insertion, detection insertion, and task completion transactionally.

### 2.4 Milestone 6D — Inference Scheduling

**Completed December 2, 2026.**

Implemented:

- Camera-specific, image-triggered scheduling.
- Active CameraSubscription retrieval with associated Subscription and Model configuration.
- Retrieval of the latest task creation time for each CameraSubscription.
- Latest available image retrieval.
- Interval-based schedule evaluation.
- Maximum image age evaluation.
- Pending inference task creation.
- Immutable Subscription and Model configuration snapshots.
- Duplicate task prevention.

Established decisions:

- Scheduling is triggered by successful image reception.
- No separate periodic inference scheduler is required for the initial release.
- PostgreSQL remains the source of truth. No application-level caching is introduced.
- `inference_schedule` remains JSONB.
- Initial schedule representation:

```json
{
  "type": "interval",
  "interval": "30s"
}
```

- Scheduling uses the latest task's `created_at`, regardless of lifecycle status.
- An assignment without previous task history is immediately due.
- A NULL `max_image_age` means there is no age restriction.
- The latest available image is retrieved once per camera and evaluated independently against each assignment.
- One image may be used by multiple CameraSubscriptions.
- The database unique constraint `(image_id, camera_subscription_id)` prevents duplicate tasks.

Scheduling is integrated into `receiveFrameHandler`.

### 2.5 Milestone 6E — Inference Job Dispatch

**Completed December 2, 2026.**

Implemented:

- Connection between scheduling and RabbitMQ dispatch.
- Job creation from newly created inference tasks.
- Image-reference retrieval from PostgreSQL.
- Image-reference caching within each dispatch operation.
- Persistent JSON message publication.
- Publisher confirmations.
- Model-specific durable queue declaration and binding.
- Task status transition to `submitted` after successful RabbitMQ acknowledgement.
- `submitted_at` recording.
- Frame-reception-to-RabbitMQ integration.

#### Queue initialization

The VISP Server owns initialization of model-specific inference job queues.

For the initial implementation, a temporary fixed Model ID constant is used:

```go
const initialInferenceModelID = "00000000-0000-4000-8000-000000000001"
```

Queue naming:

`visp.inference.jobs.<model_id>`

Exchange:

`visp.inference.jobs`

Routing key:

`model_id`

The Server declares and binds the initial model queue during startup.

Database-backed model discovery is deferred until Model management is implemented.

The Inference Engine does not access PostgreSQL or the VISP Server API. Its queue-discovery mechanism remains an interface detail to resolve during Engine implementation.

#### Publisher reliability

The publisher:

- Enables RabbitMQ publisher confirmations.
- Serializes publication operations.
- Waits for broker acknowledgement.
- Invalidates its channel when a publication outcome becomes uncertain because of context cancellation.
- Publishes persistent JSON messages.
- Uses the task ID as the correlation ID.

The publisher currently uses `mandatory=false`. Queue declaration and binding establish the intended initial routing topology, but publisher confirmation alone does not guarantee routing.

#### Dispatch workflow

`dispatchInferenceTasks(ctx, tasks)`:

1. Receives the tasks created by scheduling.
2. Retrieves image references from PostgreSQL.
3. Builds `InferenceJob` messages.
4. Publishes each message.
5. Waits for RabbitMQ confirmation.
6. Updates the task to `submitted` only after confirmation.

Tasks are processed sequentially.

If publication fails, the corresponding task remains `pending`. Tasks are persisted before dispatch and are not lost when publication fails.

There is no automatic redispatch/recovery mechanism yet. That belongs to 6G.

#### Complete image-to-job workflow

```text
receiveFrameHandler
    |
    |-- Upload image to object storage
    |
    |-- Create image record in PostgreSQL
    |
    |-- scheduleInferenceForCamera(cameraID)
    |       |
    |       |-- Retrieve active assignments
    |       |-- Evaluate schedules
    |       |-- Evaluate image age
    |       |-- Create pending tasks
    |
    |-- dispatchInferenceTasks(tasks)
    |       |
    |       |-- Retrieve image reference
    |       |-- Build inference job
    |       |-- Publish to RabbitMQ
    |       |-- Wait for publisher confirmation
    |       |-- Update task to submitted
    |
    |-- Return HTTP 201
```

Scheduling and dispatch errors are logged without rejecting an image that has already been successfully persisted.

---

## 3. Important Deferred Work

The following concerns should remain visible in the VISP Punch List.

### RabbitMQ and PostgreSQL consistency

RabbitMQ publication and PostgreSQL status updates are not atomic.

A job may be successfully acknowledged by RabbitMQ, followed by failure to update the task to `submitted`.

The job may already have been delivered while the PostgreSQL task remains `pending`.

Recovery, duplicate publication, and possible outbox implementation are deferred to 6G.

### Pending task recovery

Newly created tasks are passed directly from scheduling to dispatch.

Tasks that remain pending after publication failure or Server interruption are persisted in PostgreSQL and identifiable by their status.

Automatic redispatch and recovery are not part of 6E.

### Model queue lifecycle and discovery

The initial implementation uses a fixed Model ID.

Dynamic model discovery, queue lifecycle management, and the Engine's mechanism for discovering its queues remain future work.

### Database index review

The composite index `idx_tasks_camera_subscription_created_at` currently has a partial predicate requiring `submitted_at IS NOT NULL`.

Scheduling retrieves the latest task regardless of status, including pending tasks.

The existing non-partial index on `camera_subscription_id` still supports the lookup, but the composite index should be reconsidered during database performance review.

---

## 4. Milestone 6F — Inference Result Reception and Persistence

**Next objective:** Connect the existing RabbitMQ result consumer to the existing transactional database operations.

We have already implemented much of the underlying infrastructure. We should reuse it rather than redesign it.

### 4.1 Existing RabbitMQ Result Consumer

File:

`internal/messaging/inference_result_consumer.go`

Implemented capabilities:

- Declares the durable result exchange.
- Declares the durable result queue.
- Binds the result queue to the result routing key.
- Consumes messages asynchronously.
- Decodes result messages into `InferenceResult`.
- Reports decoding errors through `InferenceResultDelivery`.
- Provides explicit `Ack()` and `Reject(requeue)` operations.

The consumer does not use automatic acknowledgement.

The result consumer is not yet integrated into the Server's application lifecycle and result-processing workflow.

### 4.2 Existing Result Contract

`internal/messaging/inference_result.go`

```go
type InferenceResult struct {
    TaskID             string
    Status             string
    CompletedAt        time.Time
    ProcessingDuration time.Duration
    Detections         []Detection
}

type Detection struct {
    ClassID    int
    ClassName  string
    Confidence float64
    XMin       float64
    YMin       float64
    Width      float64
    Height     float64
}
```

JSON field names are already established through struct tags.

### 4.3 Existing Database Operations

File:

`internal/database/inference_result.go`

Previously implemented:

- `CreateInferenceResult`
- `CreateInferenceResultAndCompleteTask`
- Private result persistence helper.
- Transactional detection insertion.
- Task completion within the same transaction.

Existing database tests cover:

- Result containing detections.
- Result containing zero detections.
- Transaction rollback when detection insertion fails.
- Transactional task completion.
- Rollback when task update fails.

These operations should be reviewed and reused.

### 4.4 6F Checklist

- [ ] Implement asynchronous result reception from RabbitMQ.
- [ ] Correlate received results with their inference tasks.
- [ ] Validate incoming result messages.
- [ ] Handle successful inference results, including results containing zero detections.
- [ ] Persist inference result metadata.
- [ ] Persist individual detection records.
- [ ] Update the associated inference task lifecycle status.
- [ ] Ensure result persistence is transactional and consistent.
- [ ] Prevent duplicate result processing when messages are delivered more than once.
- [ ] Acknowledge messages only after successful processing or an explicitly handled failure.
- [ ] Add automated tests for result reception, validation, persistence, and duplicate delivery.

---

## 5. 6F Implementation Approach

We do not need a real inference model to implement or test the Server's result-reception workflow.

The Server can be tested using fabricated `InferenceResult` messages published directly to RabbitMQ.

A small test helper can generate:

- A successful result with detections.
- A successful result with zero detections.
- Invalid result messages.
- Duplicate result deliveries.

There is no need to implement YOLO, image processing, or model execution for 6F.

A lightweight separate test Engine may be useful later during 6H to verify the complete inter-process workflow.

### Proposed implementation sequence

**6F.1 — Result consumer initialization**

Initialize the existing `InferenceResultConsumer` during Server startup and manage its lifecycle.

**6F.2 — Asynchronous result processing**

Implement a Server-managed result-processing loop that consumes deliveries and handles decoding errors.

**6F.3 — Task correlation and validation**

Use `TaskID` to retrieve the corresponding inference task and validate the result before persistence.

**6F.4 — Result persistence**

Reuse `CreateInferenceResultAndCompleteTask` to persist result metadata, detections, and task completion transactionally.

**6F.5 — Duplicate delivery handling**

Use the existing unique constraint on `inference_results.task_id` and establish how already-processed results should be handled.

**6F.6 — Acknowledgement and rejection**

Acknowledge only after successful persistence or an explicitly handled outcome. Decide how malformed messages and unexpected persistence errors should be handled.

**6F.7 — Automated integration tests**

Use RabbitMQ and PostgreSQL integration tests with fabricated result messages.

---

## 6. Tomorrow's Starting Point

Before implementing anything, review the code that already exists.

Paste these files:

1. `internal/messaging/inference_result_consumer_test.go`
2. `internal/database/inference_result.go`

We should also review the existing Server startup and shutdown lifecycle before deciding exactly where the result consumer belongs.

The first objective is to map existing capabilities against the 6F checklist and identify what is genuinely missing.

Do not rewrite existing components or introduce new abstractions without a clear requirement.

---

## 7. Remaining Milestone 6 Work

| Submilestone | Objective | Status |
|---|---|---|
| 6A | RabbitMQ foundation | Complete |
| 6B | Messaging contracts and topology | Complete |
| 6C | Database task and result operations | Complete |
| 6D | Inference scheduling | Complete |
| 6E | Job dispatch | Complete |
| 6F | Result reception and persistence | Next |
| 6G | Failure handling and recovery | Remaining |
| 6H | Full workflow integration testing | Remaining |

Milestone 6 completion will establish the Server-side inference workflow before implementation of the independent Python Inference Engine in Milestone 7.

---

## 8. Development Principles

Continue following these principles:

- Architecture, requirements, and milestone documentation remain the project ground truth.
- Resolve design decisions before implementing them.
- Implement incrementally.
- Test each database and messaging operation before building on it.
- Preserve explicit dependency injection and package boundaries.
- Avoid unnecessary abstractions and premature model-management work.
- Record significant implementation decisions in `image-triggered-inference-schedulling.md`.
- Record deliberately deferred work in the VISP Punch List.
- Update the main architecture document after the relevant implementation decisions have been established.

**Current priority: Complete 6F using the existing consumer and database infrastructure.**

The objective is not to finish all of Milestone 6 in one sitting. Continue one well-defined piece at a time.
