# VISP — Image-Triggered Inference Workflow

## 1. Purpose

This document describes the implementation of image-triggered inference scheduling in VISP and records design decisions made during Milestone 6.

The original architecture established the responsibilities of the Camera Acquisition component, VISP Server, Inference Engine, Messaging System, Database, and File Storage.

Some implementation details were intentionally left open in the original architecture. Those details are being resolved incrementally as the system is implemented.

This document records:

- The implemented image-reception and inference-scheduling workflow.
- Decisions made during implementation.
- The reasoning behind those decisions.
- Responsibilities assigned to subsequent milestones.
- Architectural questions intentionally deferred for future releases.

The architecture document will be updated later to incorporate the decisions that have been established through implementation.

## 2. Image-Triggered Inference Scheduling

Inference scheduling is performed by the VISP Server when a newly acquired image has been successfully uploaded to file storage and its metadata has been persisted in PostgreSQL.

Scheduling is camera-specific. Only the active CameraSubscription assignments associated with the camera that submitted the image are evaluated.

The Camera Acquisition component remains independent of inference scheduling. It acquires and submits images according to camera-level acquisition configuration. It does not determine which subscriptions require inference or which models should process an image.

### 2.1 Image-Reception Workflow

The image-reception workflow is:

1. Receive and validate the incoming image and its metadata.
2. Upload the image to object storage.
3. Create the corresponding image record in PostgreSQL.
4. Invoke the Server-side inference scheduling workflow for the image's camera.
5. Return the HTTP response.

### 2.2 Inference-Scheduling Workflow

The Server evaluates the active CameraSubscription assignments associated with the camera.

For each received image:

1. Retrieve active CameraSubscription assignments for the camera, including their associated Subscription and Model configuration.
2. Retrieve the creation time of the latest inference task for each assignment, if one exists.
3. Retrieve the latest available image for the camera.
4. Evaluate each assignment's inference schedule.
5. Evaluate the image against the assignment's maximum acceptable image age.
6. Create an inference task for each due assignment with an eligible image.
7. Return the newly created tasks to the caller for subsequent dispatch.

If there are no active assignments or no available images, scheduling ends without creating tasks.

An assignment that is not yet due is skipped. An assignment that is due but has no eligible image does not receive a task. It will be evaluated again when another image from its camera is received.

### 2.3 Implemented Workflow

```text
receiveFrameHandler
    |
    |-- Validate frame and metadata
    |
    |-- Upload image to object storage
    |
    |-- Create image record in PostgreSQL
    |
    |-- scheduleInferenceForCamera(cameraID)
            |
            |-- Get active CameraSubscription details
            |       |
            |       |-- Subscription configuration
            |       |-- Model configuration
            |       |-- Latest task creation time
            |
            |-- If no active assignments, return
            |
            |-- Get latest available image for camera
            |
            |-- If no available image, return
            |
            |-- For each CameraSubscription:
            |       |
            |       |-- Evaluate interval schedule
            |       |
            |       |-- Check maximum image age
            |       |
            |       |-- Build configuration snapshots
            |       |
            |       |-- Create pending inference task if eligible
            |
            |-- Return newly created inference tasks
    |
    |-- Return HTTP 201 Created
```

## 3. Decisions Established During Implementation

### 3.1 Scheduling Trigger

**Decision:** Inference scheduling is event-driven and triggered by successful image reception.

A separate periodic inference scheduler is not introduced for the initial release.

**Reasoning:**

- Scheduling is evaluated when a new image is received.
- The Server only needs to evaluate assignments associated with that image's camera.
- If an assignment is due but no eligible image exists, the next image reception provides another opportunity to evaluate it.
- A separate periodic process is unnecessary for the initial interval-based workflow.

This does not affect the separate image-retention scheduler.

### 3.2 Camera-Specific Scheduling

**Decision:** Only CameraSubscription assignments associated with the camera that submitted the newly received image are evaluated.

The Server retrieves the assignments for that camera rather than evaluating all active assignments across the system.

**Reasoning:** Camera Acquisition is responsible for acquiring and submitting images. It does not participate in subscription or model selection.

### 3.3 PostgreSQL as the Scheduling Source of Truth

**Decision:** Scheduling configuration and state are retrieved directly from PostgreSQL. No application-level caching is introduced in the initial release.

The database provides:

- Active CameraSubscription assignments.
- Associated Subscription configuration.
- Associated Model configuration.
- Latest inference task creation time.
- Latest available image metadata.

PostgreSQL remains the source of truth for these entities.

Caching and performance optimization can be reconsidered after implementation and measurement.

### 3.4 Inference Schedule Representation

**Decision:** `inference_schedule` remains a JSONB field.

The initial release supports interval-based scheduling only.

The agreed initial representation is:

```json
{
  "type": "interval",
  "interval": "30s"
}
```

**Reasoning:**

- Interval scheduling is sufficient for the initial release.
- JSONB allows additional schedule types to be introduced in future releases without requiring a schema change for each new schedule type.
- The Server interprets and validates the schedule configuration.

The initial implementation does not support other schedule types.

### 3.5 Schedule Reference Time

**Decision:** The scheduling reference is the `created_at` timestamp of the latest inference task for the corresponding CameraSubscription.

The task's lifecycle status does not determine whether it is considered by scheduling.

Pending, submitted, completed, and failed tasks all establish a scheduling reference.

**Reasoning:**

The scheduling interval represents the minimum time between creation of inference tasks, not the time between successful inference completions.

For example, with a 30-second interval:

- Task created at 10:00:00.
- Next eligible time is 10:00:30.
- Inference completion time does not change this calculation.

An assignment without a previous inference task is immediately due.

The Server evaluates whether the current time is at or beyond:

`LastTaskCreatedAt + InferenceInterval`

The database query retrieves the latest task using `created_at`, regardless of `submitted_at` or task status.

### 3.6 Image Selection

**Decision:** The Server retrieves the latest available image for the camera, rather than retrieving an image separately for every CameraSubscription.

The database query selects images where:

`file_available = TRUE`

The image with the most recent `captured_at` timestamp is selected. An image ID provides deterministic ordering when capture timestamps are equal.

The Server evaluates this image independently against each assignment's `max_image_age`.

The same image may be used by multiple CameraSubscriptions.

### 3.7 Maximum Image Age

**Decision:** A NULL `max_image_age` means that there is no image age restriction.

When a maximum age is configured, the image is eligible only when:

`CurrentTime - ImageCapturedAt <= MaxImageAge`

The maximum image age is evaluated by the Server, not applied as a global database filter, because different assignments may have different limits.

### 3.8 Duplicate Task Prevention

**Decision:** A particular image may be associated with at most one inference task for a particular CameraSubscription.

The database enforces this using:

`UNIQUE (image_id, camera_subscription_id)`

The same image may still be used for different CameraSubscriptions.

The Server treats an existing task for the same image and CameraSubscription as an already-created task rather than creating a duplicate.

### 3.9 Configuration Snapshots

**Decision:** Each inference task stores immutable snapshots of its Subscription and Model configuration at task creation.

The Subscription snapshot contains:

- Subscription ID and name.
- Inference schedule.
- Saving policy.
- Maximum image age.

The Model snapshot contains:

- Model ID and name.
- Model reference.
- Model type.
- Model version.

**Reasoning:** Configuration may change after an inference task is created. Historical tasks must retain the configuration that was applicable when they were scheduled.

### 3.10 Task Creation and Lifecycle

**Decision:** Newly created inference tasks have the status `pending`.

The task lifecycle distinguishes between creation, successful job publication, and successful result persistence.

| Status | Meaning |
|---|---|
| `pending` | Task created and awaiting dispatch |
| `submitted` | Job successfully published to RabbitMQ |
| `completed` | Inference result successfully persisted |
| `failed` | Task reached a terminal failure |

The task's `created_at` timestamp records creation time.

The nullable `submitted_at` timestamp records successful publication to RabbitMQ. It is not the scheduling reference time.

The task lifecycle is separate from the inference result status reported by the Inference Engine.

### 3.11 Image-Reception Response

**Decision:** The Server returns HTTP 201 Created after the image and its metadata have been successfully persisted, even when inference scheduling encounters an error.

Scheduling errors are logged. A scheduling failure does not undo successful image reception.

The scheduling workflow can continue evaluating other assignments when an individual assignment encounters an error. Successfully created tasks are retained.

**Reasoning:** Image reception and inference scheduling are separate responsibilities. A scheduling failure should not cause the Camera Acquisition component to believe that an already-persisted image was rejected.

## 4. Milestone 6D — Inference Scheduling

**Status: Complete — December 2, 2026**

The following implementation work was completed:

- Retrieval of active CameraSubscription assignments and their associated Subscription and Model configuration.
- Retrieval of each assignment's latest inference task creation time.
- Retrieval of the latest available image for a camera.
- Interval schedule evaluation.
- Maximum image age evaluation, including NULL behavior.
- Creation of pending inference tasks.
- Configuration snapshots stored with each task.
- Duplicate task prevention using the database unique constraint.
- Integration with the image-reception workflow.

### 4.1 Verification

Automated tests cover:

- First inference task creation.
- Interval scheduling boundaries.
- Not-yet-due and past-due assignments.
- Invalid schedule configurations.
- Maximum image age boundaries.
- NULL maximum image age.
- Multiple CameraSubscription assignments.
- Pending tasks as scheduling references.
- Duplicate task prevention.
- Images unavailable for retrieval.
- Frame reception triggering inference task creation.
- Persisted task configuration snapshots.

The full project test suite passes:

`go test ./...`

## 5. Milestone 6E — Job Dispatch

**Status: Next milestone**

Milestone 6E connects the Server-side scheduling workflow to the existing RabbitMQ publisher implementation.

The messaging contract and RabbitMQ foundation were implemented in earlier parts of Milestone 6.

### 5.1 Intended Workflow

```text
Image received
      |
      v
6D: Schedule inference
      |
      v
Pending inference tasks created
      |
      v
6E: Build inference job messages
      |
      v
Publish jobs to RabbitMQ
      |
      +---- Publication failure
      |          |
      |          v
      |     Task remains pending
      |
      v
Publication succeeds
      |
      v
Update task status to submitted
      |
      v
Set submitted_at
```

### 5.2 Inference Job Contract

The existing inference job message contains:

```json
{
  "task_id": "...",
  "model_id": "...",
  "image_reference": "frames/<image-id>.png"
}
```

The Inference Engine retrieves the image directly from S3-compatible object storage using `image_reference`.

The Engine does not access PostgreSQL or the VISP Server API.

### 5.3 6E Responsibilities

The Server will:

1. Receive the newly created pending inference tasks from the scheduling workflow.
2. Build inference job messages according to the established messaging contract.
3. Publish the messages using the existing RabbitMQ publisher.
4. Update successfully published tasks to `submitted`.
5. Record `submitted_at` when publication succeeds.

Publication failures must not result in a task being marked `submitted`.

### 5.4 Decisions to Resolve During 6E

The following implementation details were not established by the original architecture and must be resolved during this milestone:

- How the Server obtains `image_reference` when constructing a job message from a newly created inference task.
- Whether job publication is performed directly within the image-reception request workflow or through a separate dispatch operation.
- How publisher acknowledgements and publication failures are handled.
- How task status updates interact with successful RabbitMQ publication.
- How dispatch handles partial failure when multiple tasks are created for one image.

The initial intended behavior is that a publication failure leaves the task pending, while successful publication results in the submitted status and timestamp.

The consistency window between successful publication and the corresponding PostgreSQL status update must also be considered. RabbitMQ publication and PostgreSQL updates do not form one atomic transaction.

Retry, recovery, and duplicate-delivery handling will be developed in Milestone 6G.

## 6. Decisions Deferred to Later Work

The following topics are intentionally not fully addressed by the initial implementation.

| Topic | Deferred consideration |
|---|---|
| Additional schedule types | Calendar-based, cron-like, or other scheduling strategies |
| Scheduling performance | Caching and reducing repeated PostgreSQL queries if measurements justify it |
| Multiple VISP Servers | Distributed scheduling coordination and concurrent task creation |
| Dispatch recovery | Recovery of pending tasks after Server failure or restart |
| Retry policy | Retry limits, backoff, terminal failure, and retry count handling |
| Messaging reliability | At-least-once delivery, duplicate publication, and result idempotency |
| Database/message consistency | Outbox or other mechanisms for coordinating PostgreSQL state with RabbitMQ publication |

These topics should be addressed when their corresponding requirements and milestones are implemented, rather than introducing unnecessary complexity into the initial release.

## 7. Architecture Documentation Follow-Up

This document records implementation decisions as they become established.

The original VISP architecture document should be updated after the relevant Milestone 6 work is complete, incorporating:

- Image-triggered scheduling.
- Camera-specific scheduling evaluation.
- Database-backed scheduling state.
- Interval schedule representation.
- Task creation timestamps as schedule references.
- Maximum image age semantics.
- Task configuration snapshots.
- Task lifecycle and dispatch responsibilities.
- RabbitMQ publication and recovery behavior.

The architecture document should reflect the final agreed system design, while this document retains the implementation history and rationale behind those decisions.
