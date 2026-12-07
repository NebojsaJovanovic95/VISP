# VISP Software Architecture

## 1. Logical Architecture

VISP consists of six primary components with distinct responsibilities. The architecture separates camera acquisition, platform coordination, inference processing, asynchronous communication, and data storage.

### 1.1. Camera Acquisition

Maintains connections to registered network cameras and acquires video frames.

Responsibilities:
- Maintain connections to registered RTSP cameras.
- Monitor camera connectivity and acquisition status.
- Periodically retrieve camera configuration from the VISP Server.
- Acquire frames according to the configured acquisition interval.
- Submit acquired frames to the VISP Server for processing.
- Report component health and camera acquisition status through heartbeats.

Camera Acquisition manages camera connections and frame acquisition independently of inference subscriptions. It receives and decodes video streams, extracts frames according to a configured per-camera acquisition interval, and submits those frames to the VISP Server.

The acquisition process does not determine which subscriptions require inference or which models should be executed. Those responsibilities belong to the VISP Server.

The initial implementation supports H.265/HEVC streams. RTSP session management and RTP packet reception are handled by `gortsplib`. H.265 RTP access units are processed using `mediacommon`, decoded using FFmpeg (`libavcodec`), and converted to RGBA using FFmpeg (`libswscale`). Acquired frames are encoded as PNG using Go's standard `image/png` package before submission to the VISP Server.

### 1.2. VISP Server

Coordinates platform operations, manages requests, and provides access to platform services.

Responsibilities:
- Expose interfaces for camera acquisition, applications, administrators, and external clients.
- Manage cameras, models, subscriptions, and camera-subscription assignments.
- Receive and validate incoming frames and requests.
- Store acquired images and their metadata.
- Evaluate inference schedules for active CameraSubscription assignments.
- Select eligible images and create inference tasks.
- Dispatch inference jobs through the Messaging System.
- Manage inference task lifecycles, including submission, completion, and failure.
- Receive and process inference results.
- Coordinate the persistence of inference metadata and associated detections.
- Manage component health and operational status.
- Provide access to historical inference data and associated images.

The VISP Server handles orchestration and management operations independently of the computational workload performed by Inference Engines.

The VISP Server manages inference scheduling independently of image acquisition. Scheduling is event-driven: it is triggered after a newly acquired image has been successfully stored and its metadata has been persisted in PostgreSQL. A separate periodic inference scheduler is not used in the initial release.

For each received image, the Server evaluates only the active CameraSubscription assignments associated with the camera that submitted the image. Camera Acquisition does not determine which subscriptions require inference or which models should process an image.

The Server evaluates each assignment's inference schedule and maximum acceptable image age. It selects the latest available image for the camera and checks its eligibility independently for each assignment. A particular image may be used by multiple CameraSubscription assignments, but it must not generate more than one task for the same assignment.

Scheduling configuration and state are retrieved from PostgreSQL, which remains the source of truth. No application-level scheduling cache is used in the initial release.

The Server creates an InferenceTask when an assignment is due and the selected image is eligible. Each task stores snapshots of the Subscription and Model configuration that applied when the task was created.

New tasks are dispatched through the Messaging System. A task is marked submitted only after the job publisher receives a publisher confirmation. A publication failure does not result in the task being marked submitted.

The Server does not implement an application-level retry policy or automatic retry scheduling in the initial release. It records inference failures and updates the corresponding task to failed.

### 1.3. Inference Engine

Executes computer vision models and returns inference results.

Responsibilities:
- Receive inference jobs through the Messaging System.
- Load and manage computer vision models.
- Execute inference using available compute resources, including GPU where available.
- Return inference results through the Messaging System.
- Report engine health and processing status.

Inference Engines are independent of the VISP Server and can be scaled separately. They execute inference jobs without needing to understand VISP subscriptions or application-specific business logic.

### 1.4. Messaging System

Facilitates asynchronous communication between the VISP Server and Inference Engines through RabbitMQ.

Responsibilities:
- Accept inference jobs submitted by the VISP Server.
- Route jobs to queues associated with the requested model.
- Make jobs available to compatible Inference Engines.
- Return inference results to the VISP Server.
- Support message acknowledgement and rejection.
- Retain unacknowledged messages for redelivery according to RabbitMQ delivery behaviour.

The Messaging System transports jobs and results. Decisions about which processing tasks are required, task lifecycle management, and persistence remain the responsibility of the VISP Server.

The initial messaging topology uses separate exchanges for inference jobs and inference results.

**Inference jobs**

- Direct exchange: `visp.inference.jobs`
- Routing key: `model_id`
- Durable model-specific queue: `visp.inference.jobs.<model_id>`
- Message content type: `application/json`
- Message delivery mode: persistent
- AMQP correlation ID: the corresponding `task_id`

The model identifier is used to route jobs to a compatible Inference Engine. It is distinct from `model_reference`, which identifies the model artifact in the Model configuration.

**Inference results**

- Direct exchange: `visp.inference.results`
- Routing key: `inference.result`
- Shared durable queue: `visp.inference.results`
- Message content type: `application/json`
- AMQP correlation ID: the corresponding `task_id`

The result queue is shared by the VISP Server's result consumer. The result payload's `task_id` and the AMQP correlation ID must both be present and must match.

RabbitMQ publisher confirmations are used when publishing jobs and results. A publisher confirmation indicates that RabbitMQ accepted the publication; it does not, by itself, prove that a message was routed to a queue.

Message acknowledgement is performed by the consuming component only after its required processing has succeeded. An unacknowledged message may be redelivered by RabbitMQ when its channel or connection is closed.

### 1.5. Database

Stores structured platform information and inference metadata.

Responsibilities:
- Store camera registrations and configuration.
- Store subscriptions and camera-subscription associations.
- Store application configurations and related platform metadata.
- Store inference job records and their status.
- Store inference results and detection metadata.
- Maintain current operational status of platform components and cameras.
- Optionally retain operational status history for diagnostics and monitoring.
- Store references to images and other files maintained by File Storage.

### 1.6. File Storage

Stores images and other files associated with inference results.

The initial implementation will use object storage through S3-compatible object storage solution.

Responsibilities:
- Store images associated with inference results.
- Organize stored objects using identifiable object keys.
- Provide image retrieval through object references.
- Support image retention and deletion policies.
- Keep image storage independent of the Database.

The Database stores references to stored objects rather than the actual image data or temporary access URLs.

## 2. Component Interaction

#### 2.1 Real-Time Inference Flow

1. Camera Acquisition retrieves camera configuration from the VISP Server, including connection information and the configured image acquisition interval.
2. Camera Acquisition establishes and maintains an RTSP connection to each registered camera.
3. The video stream is received and decoded into individual frames.
4. Camera Acquisition extracts frames according to the configured acquisition interval and submits them to the VISP Server with the camera identifier and capture metadata.
5. The VISP Server validates the incoming image and metadata, stores the image in File Storage, and persists the corresponding Image record in PostgreSQL.
6. After successful image persistence, the Server triggers inference scheduling for the camera that submitted the image.
7. The Server retrieves the active CameraSubscription assignments associated with that camera, together with their Subscription and Model configuration and the creation time of each assignment's latest inference task.
8. The Server retrieves the latest available image for the camera. An available image is one whose `file_available` value is `TRUE`. The most recent `captured_at` timestamp determines which image is selected; the image identifier provides deterministic ordering when capture timestamps are equal.
9. For each active CameraSubscription assignment, the Server evaluates whether its inference schedule is due and whether the selected image satisfies its `max_image_age`.
10. If the assignment is due and the image is eligible, the Server creates a pending InferenceTask containing the applicable Subscription and Model configuration snapshots.
11. The Server dispatches each newly created task by publishing an inference job to the Messaging System.
12. The Messaging System routes the job using its `model_id`. A compatible Inference Engine consumes the job, retrieves the image directly from File Storage using `image_reference`, and executes the specified model.
13. The Inference Engine publishes an inference result through the Messaging System.
14. The VISP Server consumes the result, validates its task correlation, and handles the reported outcome.
15. For a completed inference, the Server persists the InferenceResult and its Detection records and marks the corresponding InferenceTask as `completed`. For a failed inference, the Server records the failure and marks the task as `failed`.
16. The result and associated data become available through the VISP Server for retrieval by external applications.

Inference scheduling is evaluated independently for each active CameraSubscription assignment. A single acquired image may therefore generate multiple inference tasks when multiple assignments are due and the image satisfies their respective age limits.

The inference schedule is an interval-based configuration in the initial release. Its reference time is the creation time of the latest task for the corresponding CameraSubscription, regardless of that task's lifecycle status. The interval represents the minimum time between task creations, not the time between inference completions. An assignment without a previous task is immediately due.

A `NULL` `max_image_age` means that no maximum image age is applied. When a maximum age is configured, the image is eligible only when:

`CurrentTime - ImageCapturedAt <= MaxImageAge`

The same image may be used by different CameraSubscription assignments. The database enforces that the same image cannot generate duplicate tasks for the same assignment through a unique constraint on `(image_id, camera_subscription_id)`.

If an assignment is not yet due, it is skipped. If it is due but the selected image is too old, it does not receive a task. The assignment is evaluated again when another image from its camera is received.

If no active assignments or no available images exist, scheduling ends without creating tasks. An error evaluating one assignment does not prevent the Server from evaluating other assignments.

The image-reception request is considered successful once the image and its metadata have been persisted. The Server returns HTTP `201 Created` even if subsequent scheduling or job dispatch encounters an error. Such errors are logged and do not undo successful image reception.

### 2.2. VISP Query

1. A request is submitted to the VISP Server.
2. The VISP Server processes the request and retrieves the required information from the Database and/or File Storage.
3. The VISP Server returns the requested information to the requester.

### 2.3. Image Storage and Retrieval

1. The VISP Server submits an image to File Storage.
2. File Storage stores the image and returns an object reference.
3. The VISP Server stores the object reference and associated metadata in the Database.
4. When an image is requested, the VISP Server retrieves its reference from the Database.
5. The VISP Server uses that reference to retrieve the image from File Storage and makes it available to the requester.

## 3. Data Architecture

### 3.1. Data Organization

VISP data is organized into two logical domains based on the nature and lifecycle of the information they contain.

**Configuration and Registry Data**

This domain contains relatively stable entities that define the platform's registered resources and processing configurations.

- **Camera** – Represents a registered physical camera and its connection information.
- **Model** – Represents a registered computer vision model.
- **Subscription** – Defines how and when a computer vision model is used.
- **CameraSubscription** – Associates a Camera with a Subscription.

These entities may change throughout the platform's lifecycle, but generally represent longer-lived configuration information.

**Operational and Historical Data**

This domain contains chronological records generated during platform operation.

- **Image** – Represents an image acquired from a registered camera.
- **InferenceTask** – Represents a request to process an image using a particular camera subscription.
- **InferenceResult** – Represents the outcome returned from an inference task.
- **Detection** – Represents an individual object identified during inference.

Operational records are generated continuously and are expected to accumulate over time. They will therefore require independent retention, archival, backup and deletion policies.

These are logical data domains. Their separation does not necessarily imply separate databases or database servers.

### 3.2. Configuration and Registry Entities

#### 3.2.1. Camera

Represents a registered physical camera.

Proposed attributes:

- `camera_id` – Primary key.
- `camera_name` – Registered camera name.
- `rtsp_url` – Camera connection address.
- `location` – Physical installation location.
- `status` – Current camera status.
- `acquisition_interval` – Configured interval at which Camera Acquisition extracts and submits images.

Additional camera configuration may include manufacturer, model, mounting position, orientation, field of view and calibration information.

Camera configuration can change throughout its lifecycle. Cameras should be decommissioned or disabled rather than physically deleted when historical records reference them.

The acquisition interval is a camera-level configuration and is independent of inference schedules. It determines how frequently Camera Acquisition extracts images from the camera stream.

Initially, this interval is configured manually. Future versions may allow the VISP Server to calculate and adjust acquisition intervals automatically based on the requirements of active subscriptions.

#### 3.2.2. Model

Represents a registered computer vision model.

Proposed attributes:

- `model_id` – Primary key.
- `model_name` – Registered model name.
- `model_reference` – Reference to the model artifact.
- `model_type` – Model classification or task type.
- `version` – Model version.
- `status` – Current model status.

Models may be shared by multiple subscriptions. Model records should be retired or deactivated rather than physically deleted when historical inference tasks reference them.

#### 3.2.3. Subscription

Defines the processing configuration associated with a computer vision model.

Proposed attributes:

- `subscription_id` – Primary key.
- `subscription_name` – Subscription name.
- `model_id` – Foreign key referencing Model.
- `inference_schedule` – Defines when or how frequently inference is performed.
- `saving_policy` – Defines the image and inference data retention or saving behaviour associated with the subscription.
- `status` – Determines whether the processing configuration is available for use.
- `max_image_age` – Maximum acceptable age of an image when selected for inference processing. A `NULL` value means no age restriction.

A Subscription is independent of a particular Camera. This allows the same processing configuration to be reused across multiple cameras.

Subscription records should be deactivated or retired rather than physically deleted when historical records reference them.

The `inference_schedule` field is stored as JSONB. The initial release supports interval-based scheduling only. Its initial representation is:

```json
{
  "type": "interval",
  "interval": "30s"
}
```

The VISP Server interprets and validates the schedule configuration. Other schedule types are not supported in the initial release.

The inference schedule determines the minimum time between creation of inference tasks for a particular CameraSubscription assignment. The reference time is the `created_at` timestamp of the latest task for that assignment, regardless of task status. An assignment without a previous task is immediately due.

The `max_image_age` setting determines how old an image may be when selected for inference. A `NULL` value means there is no age restriction. When a maximum age is configured, the image is eligible only when its age does not exceed that value.

These settings are independent of the camera's acquisition interval. The acquisition interval determines how frequently Camera Acquisition extracts and submits images. The inference schedule determines when the Server creates processing tasks from available images.

#### 3.2.4. CameraSubscription

Associates a Camera with a Subscription.

Proposed attributes:

- `camera_subscription_id` – Primary key.
- `camera_id` – Foreign key referencing Camera.
- `subscription_id` – Foreign key referencing Subscription.
- `status` – Current assignment status. Determines whether that particular camera is actively assigned to the subscription.

A Camera can have multiple subscriptions, and a Subscription can be assigned to multiple cameras.

The combination of `camera_id` and `subscription_id` must be unique.

CameraSubscription represents the specific assignment of a processing configuration to a camera. This relationship is important because an inference task must identify the particular camera-subscription assignment that initiated the processing request.

Assignments should be deactivated or ended rather than physically deleted when historical inference tasks reference them.

### 3.3. Operational and Historical Entities

#### 3.3.1. Image

Represents an image acquired from a registered camera.

Proposed attributes:

- `image_id` – Primary key.
- `image_reference` – Reference to the image stored in file storage.
- `camera_id` – Foreign key referencing Camera.
- `camera_snapshot` – JSON snapshot of relevant camera metadata at the time of image capture.
- `captured_at` – Image capture timestamp.

The image is acquired once and can be referenced by multiple inference tasks.

For example, when a camera has multiple active subscriptions, the same acquired image may be processed independently by multiple models or processing configurations. Each resulting inference task references the same Image record.

The camera snapshot preserves historical context, including relevant information such as camera name, physical location, mounting position and orientation.

For cameras with dynamic positioning, such as PTZ cameras, the relevant position and orientation at capture time may also be included. More extensive camera movement history or telemetry can be introduced separately if required.

The Camera foreign key must use `ON DELETE RESTRICT` to prevent deletion of a camera while historical images reference it.

The Image database record and the physical image file are treated separately. The physical file may eventually be archived or deleted according to retention policies while the Image record remains available as historical metadata.

Images are acquired independently of inference tasks. An acquired image may be used by multiple InferenceTasks associated with different CameraSubscription assignments.

The capture timestamp is used to determine image age when evaluating whether an image is eligible for inference processing.

#### 3.3.2. InferenceTask

Represents an individual request to process an image using a particular CameraSubscription.

Proposed attributes:

- `task_id` – Primary key.
- `image_id` – Foreign key referencing Image.
- `camera_subscription_id` – Foreign key referencing CameraSubscription.
- `model_id` – Foreign key referencing Model.
- `subscription_snapshot` – JSON snapshot of the Subscription configuration at task creation.
- `model_snapshot` – JSON snapshot of the Model metadata at task creation.
- `status` – Current task lifecycle status.
- `created_at` – Task creation timestamp.
- `submitted_at` – Timestamp when the inference job was successfully published.
- `completed_at` – Timestamp when the task reached a completed or failed terminal state.

The task references the CameraSubscription that initiated processing and the Model used for inference.

Although the Model and Subscription are already referenced through the configuration relationships, snapshots are retained on the task to preserve the exact configuration context at the time of processing.

The Model and Subscription snapshots are captured when the task is created and must not be reconstructed from the current configuration records.

The task lifecycle uses the following statuses:

| Status | Meaning |
|---|---|
| `pending` | Task created and awaiting dispatch |
| `submitted` | Inference job successfully published to RabbitMQ |
| `completed` | Inference result successfully persisted |
| `failed` | Task reached a terminal failure |

A newly created task has the `pending` status. The Server changes the status to `submitted` only after successful job publication is confirmed by RabbitMQ. The `submitted_at` timestamp records that successful publication.

A task becomes `completed` after the Server has successfully persisted the completed inference result and its detections. A task becomes `failed` when the Engine reports a failed inference outcome and the Server records that failure.

Task lifecycle status is distinct from the inference outcome reported in an inference result message.

The `created_at` timestamp is the scheduling reference for its CameraSubscription assignment. The latest task's creation time is used regardless of whether that task is pending, submitted, completed, or failed. `submitted_at` and `completed_at` are not used as scheduling reference timestamps.

The CameraSubscription and Model foreign keys must use `ON DELETE RESTRICT` to prevent deletion of referenced configuration records. The Image foreign key must also protect historical task references.

For a given CameraSubscription assignment, an image must not generate duplicate InferenceTasks. The database enforces this using a unique constraint on `(image_id, camera_subscription_id)`.

The same Image may nevertheless be referenced by multiple InferenceTasks when different CameraSubscription assignments require processing.

The initial release does not implement application-level task retries, retry scheduling, or automatic retry recovery.

#### 3.3.3. InferenceResult

Represents a completed inference outcome returned by an Inference Engine after processing an InferenceTask.

Proposed attributes:

- `result_id` – Primary key.
- `task_id` – Foreign key referencing InferenceTask.
- `status` – Inference outcome.
- `completed_at` – Inference completion timestamp.
- `processing_duration` – Time taken to execute inference.
- `detection_count` – Number of detections produced.
- `result_metadata` – Optional JSON containing additional inference execution information.

The result status is separate from the task status. Task status tracks the lifecycle of the processing request, while result status describes the outcome reported by the Inference Engine.

The Inference Engine reports one of two outcomes:

- `completed` – Inference processing completed successfully.
- `failed` – Inference processing did not complete successfully.

Only completed inference outcomes are persisted as InferenceResult records. When the Engine reports `failed`, the VISP Server records the failure and marks the associated InferenceTask as `failed`; it does not persist an InferenceResult or Detection records for that failed outcome.

A successful inference can produce zero or more detections. An empty detection collection represents a valid inference result when no objects are identified.

An InferenceTask produces at most one final InferenceResult. The task and result records must be retained consistently so that historical results do not become detached from their originating tasks.

The result message includes the task identifier, inference outcome, completion timestamp, processing duration, and detections. The task identifier in the message must match the AMQP correlation ID.

#### 3.3.4. Detection

Represents an individual object identified during an inference operation.

Proposed attributes:

- `detection_id` – Primary key identifying the detection.
- `result_id` – Foreign key referencing InferenceResult.
- `class_id` – Model-defined class identifier.
- `class_name` – Human-readable object class.
- `confidence` – Confidence score assigned by the model.
- `bounding_box` – Coordinates describing the detected object's location in the image.

Each detection belongs to exactly one InferenceResult. An InferenceResult can have zero or many detections.

Detections are stored as individual database records rather than embedded in a JSON field. This allows detections to be queried independently by class, confidence, camera and time range.

`class_name` is stored alongside `class_id` so historical records remain understandable if a model's class definitions change.

Bounding-box coordinates should use normalized values between 0 and 1, making them independent of the original image resolution.

The image associated with a detection is resolved through its relationships:

`Detection → InferenceResult → InferenceTask → Image`

A separate `image_id` in the Detection table is unnecessary because the image can be determined through these relationships.

The `result_id` foreign key must use `ON DELETE RESTRICT` to protect detections associated with historical inference results.

### 3.4 Entity Relationships

#### 3.4.1 Entity Relationship Diagram

```mermaid
erDiagram
    CAMERA ||--o{ CAMERA_SUBSCRIPTION : has
    SUBSCRIPTION ||--o{ CAMERA_SUBSCRIPTION : assigned_to
    MODEL ||--o{ SUBSCRIPTION : configures

    CAMERA ||--o{ IMAGE : captures
    IMAGE ||--o{ INFERENCE_TASK : processed_by
    CAMERA_SUBSCRIPTION ||--o{ INFERENCE_TASK : initiates
    MODEL ||--o{ INFERENCE_TASK : executes

    INFERENCE_TASK ||--o| INFERENCE_RESULT : produces
    INFERENCE_RESULT ||--o{ DETECTION : contains
```

#### 3.4.2. Relationship Descriptions

- `Camera` – `Subscription`: A many-to-many relationship resolved through `CameraSubscription`.
- `Model` – `Subscription`: A model can be referenced by multiple subscriptions.
- `Image` – `InferenceTask`: An acquired image can be processed by multiple inference tasks, allowing multiple subscriptions to process the same frame without duplicating the image.
- `CameraSubscription` – `InferenceTask`: Each task identifies the specific camera-subscription assignment that initiated processing.
- `InferenceTask` – `InferenceResult`: Each task can produce at most one final result.
- `InferenceResult` – `Detection`: Each result can contain zero or more detections.

#### 3.4.3. Relationship Constraints

1. A `CameraSubscription` must reference one existing `Camera` and one existing `Subscription`.
2. A `CameraSubscription` combination of `camera_id` and `subscription_id` must be unique.
3. An `InferenceTask` must reference one existing `Image`, `CameraSubscription` and `Model`.
4. The `Model` referenced by an `InferenceTask` must match the `Model` configured by the `Subscription` associated with its `CameraSubscription` when the task is created.
5. An `InferenceResult` must reference one existing `InferenceTask`.
6. A `Detection` must reference one existing `InferenceResult`.
7. An Image may be processed by multiple CameraSubscription assignments, but the same Image must not generate more than one InferenceTask for the same CameraSubscription assignment.

### 3.5. Data Integrity and Retention

#### 3.5.1. Referential Integrity

VISP must preserve the relationships between configuration entities and historical operational records.

Foreign-key relationships referencing historical records must use `ON DELETE RESTRICT` to prevent the physical deletion of records that are still referenced.

The following relationships must be protected:

- `Camera` → `Image`
- `Image` → `InferenceTask`
- `CameraSubscription` → `InferenceTask`
- `Model` → `InferenceTask`
- `InferenceTask` → `InferenceResult`
- `InferenceResult` → `Detection`

Configuration entities must also retain their relationships while referenced by other configuration records. For example, a `Subscription` must not be physically deleted while a `CameraSubscription` references it.

The database must preserve referential integrity so that historical records cannot become detached from their associated configuration or operational records.

#### 3.5.2. Configuration Lifecycle Management

Configuration entities are intended to be long-lived records and should be deactivated, retired or decommissioned rather than physically deleted.

This applies to:

- `Camera`
- `Model`
- `Subscription`
- `CameraSubscription`

The status of each entity determines its availability for future platform operations.

Subscription status determines whether a processing configuration is available for use, while CameraSubscription status determines whether a particular camera is actively assigned to that subscription.

Deactivating or retiring a configuration entity must not affect historical inference tasks or results that reference it.

Retiring a Subscription must prevent new inference tasks from being generated through its associated camera assignments. Existing CameraSubscription records and historical inference records must remain intact.

#### 3.5.3. Historical Data Preservation

Operational records must preserve the relevant configuration context that existed when the associated operation occurred.

Snapshots are retained to prevent changes to current configuration records from altering the interpretation of historical data.

The following snapshots are maintained:

- `Image.camera_snapshot` – Preserves relevant camera metadata at the time of image capture.
- `InferenceTask.subscription_snapshot` – Preserves the subscription configuration at the time the inference task was created.
- `InferenceTask.model_snapshot` – Preserves model metadata at the time the inference task was created.

Snapshots must be captured when their associated records are created and must not be reconstructed from current configuration records.

Historical records should remain interpretable even when cameras, subscriptions or models are subsequently modified, deactivated or retired.

#### 3.5.4. Data Retention and Archival

VISP must support independent retention policies for operational metadata and the physical files associated with inference operations.

The database records and physical image files are treated separately. An image file stored in S3-compatible object storage solution may be archived or deleted while its corresponding Image database record remains available.

Retention policies may apply independently to:

- Image records and their associated metadata.
- Physical image files stored in File Storage.
- InferenceTask records.
- InferenceResult records.
- Detection records.

For example, image files may be retained for a shorter period than inference metadata. This allows detection records and historical inference results to remain available even after the original image has expired.

The `detection_count` stored in an InferenceResult represents the number of detections originally produced by inference, even if individual Detection records are subsequently removed by retention policies.

### 3.6 Data Retrieval

#### 3.6.1. Inference Result Retrieval

Inference results can be retrieved independently of their associated detection records.

VISP supports two levels of result retrieval:

1. **Standard retrieval** – Returns the `InferenceResult` metadata without loading its associated Detection records.

```json
{
  "result_id": 1042,
  "task_id": 582,
  "status": "completed",
  "completed_at": "2026-11-17T14:30:00Z",
  "processing_duration": 0.42,
  "detection_count": 3
}
```

2. **Detailed retrieval** – Returns the same result metadata, along with its associated detections.

```json
{
  "result_id": 1042,
  "task_id": 582,
  "status": "completed",
  "completed_at": "2026-11-17T14:30:00Z",
  "processing_duration": 0.42,
  "detection_count": 3,
  "detections": [
    {
      "detection_id": 1,
      "class_id": 0,
      "class_name": "person",
      "confidence": 0.96,
      "bounding_box": [0.12, 0.18, 0.35, 0.82]
    }
  ]
}
```

Detection records are stored independently in the database and assembled into a collection when detailed results are requested. This avoids duplicating detection data within the InferenceResult record and allows clients to retrieve only the information they require.

The `detection_count` attribute provides the number of detections originally produced during inference without requiring the associated Detection records to be retrieved. Consequently, the number of detections included in a detailed response may differ from `detection_count` if individual Detection records have been removed under a retention policy.

This approach supports both lightweight result queries and detailed inspection of individual inference results.

#### 3.6.2. Detection Queries

Detection records can be queried independently of their associated InferenceResult records.

VISP supports filtering detections using the following criteria:

- **Camera** – Retrieve detections originating from a particular camera.
- **Time Range** – Retrieve detections based on the image capture timestamp.
- **Object Class** – Filter detections by their identified class.
- **Confidence** – Filter detections using a minimum confidence threshold.

These criteria can be combined to support more specific queries. For example, retrieving all person detections from a particular camera within a specified time range and above a defined confidence threshold.

Detection queries use the existing relationships between Detection, InferenceResult, InferenceTask and Image to resolve the associated camera and image capture timestamp.

The `captured_at` attribute of the Image record is used as the time reference for detection queries. This represents when the image was acquired, rather than when inference processing was completed.

This avoids duplicating camera and timestamp information in the Detection table while allowing detections to be searched across the platform.

#### 3.6.3. Image Retrieval

Images associated with inference results and detections are retrieved through their existing database relationships.

To retrieve images associated with detection queries, VISP follows the relationships between Detection, InferenceResult, InferenceTask and Image to identify the corresponding Image records.

The retrieval process consists of:

1. Retrieve Detection records matching the requested query criteria.
2. Identify their associated InferenceResult and InferenceTask records.
3. Resolve the corresponding Image records.
4. Retrieve the physical image files from File Storage using their `image_reference`.
5. Associate the retrieved images with their corresponding inference results and detections.

Multiple detections or inference tasks may reference the same Image. VISP should identify unique Image records and retrieve each corresponding physical image only once per request.

When presenting detections alongside their associated images, applications can use the stored bounding-box coordinates to overlay detected objects on the original image.

Image retrieval must also account for retention policies. An Image database record may remain available after its associated physical file has been archived or deleted. In such cases, VISP must be able to identify that the original image is no longer available.

## 4. Deployment Architecture

### 4.1 Deployment Overview

VISP is designed to support both single-machine and distributed deployments.

The initial deployment will run all platform components on a single Linux machine. This provides a straightforward environment for development, testing, and initial operation.

The architecture allows individual components to be deployed independently across multiple machines as deployment requirements evolve. This includes running Camera Acquisition on a separate machine with network access to the registered cameras and VISP Server, as well as distributing VISP Server instances and Inference Engines across multiple machines.

The deployment model is intended to provide flexibility and independent scalability without requiring a distributed deployment in the initial release.

### 4.2 Deployment Components

#### 4.2.1 Camera Acquisition

Camera Acquisition is an independently deployable component that maintains connections to registered cameras, acquires video frames, and submits them to the VISP Server.

For the initial release, a single Camera Acquisition instance will manage the registered cameras. The architecture should allow multiple independent Camera Acquisition instances to be deployed in the future, with each instance managing a separate group of cameras.

Centralized management and coordination of multiple Camera Acquisition instances is outside the scope of the initial release.

#### 4.2.2 VISP Server

The VISP Server is independently deployable and communicates with the Database, File Storage, and Messaging System to coordinate platform operations.

For the initial release, a single VISP Server instance will handle incoming requests and platform operations.

The architecture should support multiple identical VISP Server instances running concurrently. A load balancer can distribute incoming requests across available instances, allowing the platform to scale horizontally as demand increases.

Each instance should be capable of handling requests independently without relying on instance-specific application state. Shared platform data and operational state are maintained through the centralized Database and File Storage.

#### 4.2.3 Messaging System

The Messaging System provides asynchronous communication between the VISP Server and Inference Engines.

For the initial release, a single Messaging System deployment will serve the platform components.

The architecture should allow the Messaging System to support increasing message volumes and multiple Inference Engine instances as platform demand grows.

The Messaging System is a shared service used by VISP Server instances and Inference Engines. It should be independently deployable from these components.

#### 4.2.4 Inference Engine

The Inference Engine is independently deployable and consumes inference jobs from the Messaging System.

For the initial release, a single Inference Engine instance will process inference jobs.

The architecture should support multiple Inference Engine instances running concurrently. Additional instances can be deployed to increase inference processing capacity independently of the VISP Server.

Inference Engines may run on separate machines equipped with suitable CPU or GPU resources. The Messaging System distributes available inference jobs to compatible engines.

#### 4.2.5 Database

The Database stores VISP configuration, registry information, operational state, and historical inference metadata.

For the initial release, a single Database deployment will serve all VISP components.

The Database is independently deployable and accessible over the network to authorized VISP Server instances.

Database replication, clustering, and other high-availability or scaling mechanisms may be introduced in the future as operational requirements evolve.

#### 4.2.6 File Storage

File Storage stores images and other files associated with inference results.

For the initial release, a single File Storage deployment will serve the platform. The storage service is independently deployable and accessible to authorized platform components over the network.

All VISP Server instances access the same logical File Storage service, allowing them to retrieve and store files regardless of which instance handles a request.

Storage capacity and availability can be expanded in the future through additional storage resources or appropriate scaling mechanisms.

### 4.3 Deployment Configurations

#### 4.3.1 Initial Single-Machine Deployment

The initial VISP deployment will run all platform components on a single Linux machine.

The deployment includes Camera Acquisition, VISP Server, Messaging System, Inference Engine, Database, and File Storage.

Network cameras connect to the machine over the local network using RTSP. Platform components communicate through their defined interfaces, maintaining the separation of responsibilities established in the logical architecture.

This configuration provides a straightforward environment for initial development, testing, and operation while preserving the ability to distribute components across multiple machines in the future.

Each platform component will run as a separate process, maintaining independent execution and lifecycle management even when sharing the same host.

#### 4.3.2 Distributed Deployment

VISP components can be deployed across multiple machines according to network topology, processing requirements, and available resources.

Camera Acquisition can run on machines with access to the registered cameras and VISP Server. Multiple instances may manage separate groups of cameras as deployment requirements grow.

VISP Server instances can run across multiple machines, with incoming requests distributed through a load balancer.

Inference Engines can run on separate machines equipped with suitable processing resources. Additional instances can be deployed independently to increase inference capacity.

The Messaging System, Database, and File Storage provide shared services accessible to the distributed components.

### 4.4 Scalability and Distribution

VISP is designed to allow individual components to scale independently according to platform demand.

- **Camera Acquisition:** Multiple instances can be deployed to manage separate groups of cameras.
- **VISP Server:** Multiple interchangeable instances can handle incoming requests, with a load balancer distributing traffic.
- **Inference Engine:** Additional instances can be deployed independently to increase inference processing capacity.
- **Messaging System:** Must support increasing message volumes and communication with multiple Inference Engine instances.
- **Database and File Storage:** Initially operate as logically centralized services. Replication, clustering, and other scaling mechanisms may be introduced as requirements evolve.

The initial implementation will prioritize a straightforward single-machine deployment while preserving the architectural flexibility to distribute and scale components independently.

## 5. Interface Architecture

### 5.1 Interface Overview

VISP components communicate through defined interfaces that establish clear boundaries between their responsibilities.

Communication interfaces are designed to support independent component execution and deployment, whether components run on the same machine or across multiple machines.

The architecture uses synchronous communication where an immediate response is required and asynchronous messaging for operations that can be processed independently.

Each interface defines the information exchanged and the responsibilities of the communicating components. Implementation details and specific communication technologies will be established during development.

### 5.2 Camera Acquisition ↔ VISP Server

Communication between Camera Acquisition and the VISP Server is synchronous. Two separate reporting interfaces are used, heartbeat and camera-status reporting.

Camera Acquisition periodically requests its camera configuration from the VISP Server. The configuration includes the registered cameras and the information required to establish and maintain their connections.

Camera Acquisition submits acquired frames to the VISP Server along with the camera identifier and associated capture metadata.

Camera Acquisition reports its component health through a periodic heartbeat interface. This allows the VISP Server to monitor the availability of the acquisition instance independently of individual camera connectivity.

Individual camera connectivity and acquisition status are reported through a separate camera status interface. This allows the VISP Server to monitor the operational state of each camera independently of the acquisition component.

The VISP Server remains responsible for resolving active subscriptions and determining the inference processing required for each submitted frame.

### 5.3 VISP Server ↔ Messaging System

Communication between the VISP Server and Messaging System is asynchronous.

The VISP Server submits inference jobs to the Messaging System after determining the subscriptions and models applicable to an acquired frame.

Each submitted job includes a unique task identifier, the required model reference, and the input image reference and associated metadata.

The Messaging System makes submitted jobs available to compatible Inference Engines and retains pending jobs until they can be processed.

Inference Engines retrieve the required images directly from File Storage using the references provided in their jobs.

Upon completion, Inference Engines return their results through the Messaging System. The VISP Server consumes these results and manages the corresponding task lifecycle and persistence.

The Messaging System is responsible for transporting jobs and results, while the VISP Server remains responsible for orchestration, task management, and failure handling.

### 5.4 Messaging System ↔ Inference Engine

Communication between the Messaging System and Inference Engines is asynchronous.

Inference Engines consume inference jobs from model-specific queues. Each job contains a `task_id`, `model_id`, and `image_reference`.

The Engine uses `model_id` to select the model compatible with the job. It retrieves the input image directly from File Storage using `image_reference` and executes the specified model using its available processing resources.

The Inference Engine does not access the VISP Database or VISP Server API. It communicates with the platform through RabbitMQ and retrieves input images directly from File Storage. Its access to File Storage is read-only.

After processing, the Engine publishes an inference result to the direct exchange `visp.inference.results`, using the routing key `inference.result`. The result includes:

- `task_id` – Identifier of the task being processed.
- `status` – `completed` or `failed`.
- `completed_at` – Inference completion timestamp.
- `processing_duration` – Processing duration in nanoseconds.
- `detections` – Detection records produced by successful inference.

Each detection includes `class_id`, `class_name`, `confidence`, `x_min`, `y_min`, `width`, and `height`. Bounding-box values use normalized image coordinates.

The Engine sets the AMQP correlation ID to the same `task_id` included in the result payload. For failed outcomes, it may provide an optional `failure_reason` AMQP header.

The Engine acknowledges an inference job only after the result publication has been confirmed. If result publication fails, the job remains unacknowledged so RabbitMQ can redeliver it.

The Messaging System distributes jobs to compatible Inference Engines and manages message delivery independently of inference execution. The VISP Server remains responsible for interpreting results and managing task state.

### 5.5 VISP Server ↔ Database

The VISP Server is the exclusive component responsible for accessing the Database.

All database operations are performed through the VISP Server, including configuration management, operational status updates, inference task management, result persistence, and historical data retrieval.

Other platform components do not access the Database directly. They communicate with the VISP Server through their defined interfaces, ensuring that database operations and data integrity remain centrally managed.

The Database is independently deployable and accessible to authorized VISP Server instances over the network.

### 5.6 VISP Server ↔ File Storage

The VISP Server is responsible for managing image and file storage operations.

When Camera Acquisition submits an image, the VISP Server stores the image in File Storage and records its storage reference and associated metadata in the Database.

The VISP Server retrieves stored images when responding to requests for historical inference data and associated images.

Inference Engines are granted read-only access to File Storage to retrieve input images required for inference jobs. They do not have direct access to the Database or permission to modify or delete stored files.

The VISP Server remains responsible for managing file availability, retention, and archival in accordance with platform policies.

### 5.7 External API

The VISP Server provides an API as the primary interface for external clients and applications to interact with the VISP platform.

The API provides access to platform management and data operations, including camera management, model and subscription management, camera-subscription assignments, component status, and historical inference data.

External clients do not access the Database, Messaging System, or File Storage directly. All platform operations are handled through the VISP Server, which coordinates access to the underlying services.

The API is designed to support integration with external applications and future development of platform interfaces, including a web dashboard.

The initial external API will use REST over HTTP/HTTPS. This provides a standardized interface for platform management and data retrieval while supporting integration with external applications.

## 6. Technology Stack

### 6.1 Technology Stack Overview

VISP uses a modular technology stack that supports independent component development, deployment, and scaling.

Technology selections prioritize reliability, maintainability, performance, and compatibility with Linux-based environments.

The initial technology stack will focus on supporting the core platform capabilities while allowing individual technologies to be replaced or extended as requirements evolve.

### 6.2 Programming Languages

Go is the primary programming language for VISP platform development, including Camera Acquisition, VISP Server, and supporting platform services.

Python will be used for the initial Inference Engine implementation, leveraging its established computer vision and machine learning ecosystem.

The separation between platform services and inference execution allows components to be implemented in different programming languages, provided they adhere to their defined communication interfaces.

### 6.3 Database

PostgreSQL will be used as the relational database management system for VISP.

It will store platform configuration, registry information, operational state, inference task metadata, results, and detection records.

PostgreSQL provides relational integrity, transaction support, and JSONB capabilities required by the VISP data architecture.

The database will be independently deployable and accessible to authorized VISP Server instances.

### 6.4 Messaging System

RabbitMQ will be used as the messaging system for asynchronous communication between the VISP Server and Inference Engines.

It will facilitate the distribution of inference jobs to compatible workers and the delivery of inference results back to the VISP Server.

RabbitMQ will provide durable exchanges and queues, persistent job messages, publisher confirmations, manual consumer acknowledgements, and message redelivery for unacknowledged deliveries.

The VISP Server remains responsible for inference task lifecycle management, result persistence, and failure handling. The initial release does not implement an application-level retry policy or automatic retry scheduling. RabbitMQ redelivery of an unacknowledged message is distinct from an application-level inference retry policy.

### 6.5 File Storage

VISP will use an S3-compatible object storage interface for storing images and other files associated with inference operations.

The storage solution must support self-hosted, on-premises deployments without requiring a dependency on a specific cloud provider.

The architecture will also support cloud-hosted object storage where required by a deployment.

The VISP Server will manage image uploads, retrieval, retention, and archival. Inference Engines will have read-only access to retrieve images using references provided in inference jobs.

The database will store object references and associated metadata rather than image contents.

Storage implementations will be replaceable without requiring changes to the core VISP data architecture or component interfaces.

### 6.6 Camera Acquisition and Video Processing

Camera Acquisition uses RTSP as the primary protocol for connecting to network cameras and receiving video streams.

The Go-based Camera Acquisition component uses **gortsplib** as its RTSP client library.

Video acquisition and frame extraction are organized into separate responsibilities:

- **RTSP Client:** Establishes and maintains connections to network cameras and receives their video streams using `gortsplib`.
- **RTP Processing:** Reconstructs H.265 access units from received RTP packets using `gortsplib` and `mediacommon`.
- **Video Decoder:** Decodes H.265 video using FFmpeg (`libavcodec`).
- **Pixel Format Conversion:** Converts decoded video frames to RGBA using FFmpeg (`libswscale`).
- **Frame Acquisition:** Extracts frames according to the configured acquisition interval and submits them to the VISP Server with the associated camera identifier and capture metadata.
- **Image Encoding:** Encodes acquired frames as PNG using Go's standard `image/png` package.

The initial implementation supports H.265/HEVC video streams.

The acquisition interval is configured independently for each camera. It determines how frequently frames are extracted from the incoming stream and is independent of the inference schedules configured through Subscriptions.

The initial implementation uses manually configured acquisition intervals. Future versions may allow VISP to calculate and adjust these intervals automatically based on the requirements of active subscriptions.

The VISP Server is responsible for inference scheduling and selecting eligible images for processing. Camera Acquisition does not manage subscriptions or determine which models should be executed.

RTSP is the primary acquisition method for the initial release. Support for camera-provided image snapshots may be evaluated as an alternative acquisition method in the future.

The separation between stream reception, frame decoding, and frame acquisition also provides flexibility for future video-processing capabilities without requiring changes to the core camera connection responsibilities.

### 6.7 API and Communication

VISP will use HTTP-based communication for synchronous interactions between platform components and external clients.

The VISP Server will expose a REST API as the primary interface for external applications, administrators, and other authorized clients.

The API will support platform management operations, status reporting, and retrieval of historical inference data and associated images.

HTTP will be used for local development environments, while HTTPS will be used for production deployments to secure communication between clients and the VISP Server.

Internal communication between Camera Acquisition and the VISP Server will use HTTP-based interfaces for configuration retrieval, frame submission, and operational status reporting.

Asynchronous communication between the VISP Server and Inference Engines will use RabbitMQ, as described in Section 6.4.

Communication protocols and interfaces will remain independent of the physical deployment topology, allowing components to communicate whether deployed on the same machine or across multiple machines.

Inference Engines will retrieve input images directly from File Storage using the object references provided in inference jobs. This communication will use the storage API synchronously and does not require the Messaging System.

### 6.8 Deployment and Containerization

VISP will target Linux-based deployment environments.

Platform components will be packaged as independent containers to support consistent deployment, isolation, and lifecycle management.

Container images will follow OCI-compatible standards, allowing VISP components to run using compatible container runtimes such as Docker and Podman.

The initial deployment will support running all platform components on a single machine using a Compose-compatible deployment configuration.

The deployment architecture will allow individual components to be deployed independently across multiple machines as platform requirements evolve.

Container orchestration platforms such as Kubernetes may be evaluated for future distributed deployments. Kubernetes is not a requirement for the initial release.

### 6.9 Development and Testing Tools

VISP development will use Git for version control and source code management.

Automated testing will be incorporated throughout development, including unit tests, integration tests, and component-level testing.

The Go components will use the Go testing framework and associated tooling. The Python-based Inference Engine will use Python-compatible testing tools.

Development and testing environments will support containerized execution to maintain consistency between development and deployment environments.

Continuous Integration (CI) may be introduced to automate testing, code validation, and build processes as the project matures.
