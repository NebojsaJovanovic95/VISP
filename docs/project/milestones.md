# VISP Implementation Milestones

This document tracks the major implementation milestones for VISP. Each milestone represents a meaningful stage of development with a defined outcome.

The milestones follow the initial software architecture and focus on delivering a functional initial release. Implementation details may evolve as development progresses.

## Milestone 1 – Project Foundation

**Status:** Complete
**Completed:** November 17, 2026

**Objective:** Establish the development foundation for the Go-based VISP platform.

**Deliverables:**

- [x] Initialize the Go module using the VISP repository module path.
- [x] Establish the initial repository structure.
- [x] Create independent application entry points for VISP Server and Camera Acquisition.
- [x] Establish internal package boundaries for Go components.
- [x] Establish automated testing conventions using Go's standard testing package.
- [x] Create a Makefile for common development commands.
- [x] Establish build output conventions and Git ignore rules.
- [x] Verify that both Go applications build and run independently.

**Outcome:** A clean, runnable Go project foundation ready for application development.

## Milestone 2 – Database Foundation

**Status:** Complete

**Completed:** November 18, 2026

**Objective:** Establish PostgreSQL as the platform's structured data store.

**Deliverables:**

- [x] Configure PostgreSQL for local development.
- [x] Establish database connection management in the VISP Server.
- [x] Implement Goose database migrations.
- [x] Create the initial configuration and registry tables.
- [x] Create the initial operational and historical data tables.
- [x] Implement primary keys, foreign keys, unique constraints, and validation constraints.
- [x] Verify database connectivity through the VISP Server.
- [x] Test the required database relationships and constraints.

**Outcome:** The database schema is implemented, validated, and accessible through the VISP Server.

### Milestone 3 — VISP Server Foundation

**Status:** Complete

**Completed:** November 18, 2026

**Objectives:**
Establish the VISP Server as the central application component responsible for configuration, database connectivity, HTTP API access, and application lifecycle management.

**Deliverables:**

- [x] Implement centralized application configuration.
- [x] Initialize PostgreSQL connection pool through the database package.
- [x] Establish HTTP server startup and lifecycle management.
- [x] Implement HTTP request routing.
- [x] Implement health check endpoint (`GET /health`).
- [x] Implement graceful shutdown on interrupt and termination signals.
- [x] Support configurable HTTP server address.
- [x] Implement HTTP request logging middleware.
- [x] Log request method, path, response status, and duration.
- [x] Add unit tests for health endpoint and request logging middleware.
- [x] Verify application formatting, tests, static analysis, and builds.

**Completion Criteria:**

- VISP Server starts successfully using application configuration.
- PostgreSQL connectivity is established during startup.
- Health endpoint responds successfully.
- HTTP requests are logged consistently.
- Server shuts down gracefully on termination signals.
- Automated tests pass and application builds successfully.

**Outcome:** The VISP Server provides the initial application foundation, with centralized configuration, PostgreSQL connectivity, HTTP API routing, health monitoring, request logging, and graceful application shutdown.

## Milestone 4 – Camera Acquisition

**Status:** In Progress

**Objective:** Implement independent camera connectivity and image acquisition.

### Milestone 4A – Camera Acquisition

**Status:** Complete

**Deliverables:**

- [x] Establish the Camera Acquisition Go application.
- [x] Implement RTSP connections using gortsplib.
- [x] Implement video decoding and frame extraction.
- [x] Support per-camera acquisition intervals.
- [x] Retrieve camera configuration from the VISP Server.

### Milestone 4B – Frame Submission

**Status:** Complete

**Deliverables:**

- [x] Implement the Server frame-submission endpoint (`POST /api/frames`).
- [x] Validate incoming frame metadata and image data.
- [x] Implement the Acquisition HTTP client for frame submission.
- [x] Submit acquired frames and capture metadata to the VISP Server.
- [x] Implement asynchronous frame submission using a worker and channel.
- [x] Add automated tests for frame submission and error handling.
- [x] Verify acquisition frame handoff and run the Go race detector.

**Outcome:** Live frame acquisition and submission were successfully verified using a physical network camera.
**Live Integration Verification:** Successfully tested frame acquisition and submission using a physical RTSP camera. Camera Acquisition retrieved the camera configuration, acquired frames at the configured five-second interval, and submitted them to the VISP Server, which acknowledged submissions with HTTP 201 Created.

### Milestone 4C – Component Heartbeat

**Status:** Completed

**Deliverables:**

- [x] Implement periodic heartbeat reporting from Camera Acquisition to the VISP Server.
- [x] Implement a Server endpoint to receive component heartbeats.
- [x] Log received heartbeats on the VISP Server.

**Completion Criteria:**

- [x] Camera Acquisition periodically sends heartbeat requests to the VISP Server.
- [x] The VISP Server successfully receives heartbeat requests.
- [x] Heartbeat reporting stops cleanly when Camera Acquisition shuts down.
- [x] Automated tests pass and the components build successfully.
- [x] Live integration testing confirms heartbeat requests are received by the VISP Server.

**Implementation Notes:**

- Camera Acquisition sends a heartbeat every 30 seconds using `POST /api/heartbeat`.
- The Server logs each received heartbeat.
- Heartbeat reporting is independent of individual camera connection status.
- No heartbeat persistence, component registry, or database tracking is currently implemented.

**Outcome:** The VISP Server receives periodic operational heartbeats from Camera Acquisition, providing a basic mechanism for monitoring component availability.

### Milestone 4D – Individual Camera Health

**Status:** Completed

**Deliverables:**

- [x] Implement individual camera connection and health reporting.
- [x] Report camera connection failures to the VISP Server.
- [x] Receive and log individual camera operational status in the VISP Server.

**Completion Criteria:**

- [x] Camera Acquisition retrieves its configuration from the VISP Server.
- [x] Active cameras can be connected to and frames can be acquired.
- [x] Acquired frames and capture metadata can be submitted to the VISP Server.
- [x] Component heartbeat reporting is operational.
- [x] Individual camera health is reported to the VISP Server.
- [x] Automated tests pass and the component builds successfully.

**Implementation Notes:**

- Camera Acquisition reports `connected` after successful RTSP playback startup.
- Unexpected RTSP failures are reported as `disconnected`, including the associated error.
- The VISP Server receives and logs camera status reports. Persistent status tracking is not implemented.
- Automatic camera reconnection and recovery are not implemented.

**Outcome:** VISP can connect to registered network cameras, acquire images, submit them to the Server, and report the operational health of the acquisition component and individual cameras.

## Milestone 5 – Image Storage

**Objective:** Implement image storage and retrieval using S3-compatible object storage.

### Milestone 5A – Object Storage Integration

**Status:** Completed

- [x] Establish the object storage service for local development.
- [x] Configure the VISP Server to connect to the object storage service.
- [x] Implement object storage client initialization and connection management.
- [x] Verify that the VISP Server can successfully communicate with object storage.

### Milestone 5B – Image Upload

**Status:** Completed

- [x] Implement image upload to object storage.
- [x] Implement object-reference management.
- [x] Integrate image uploads into the existing frame submission workflow.

### Milestone 5C – Image Metadata

**Status:** Completed

- [x] Implement image metadata persistence in PostgreSQL.
- [x] Associate image records with their originating cameras.
- [x] Capture camera configuration snapshots at image capture time.
- [x] Store object references alongside image metadata.
- [x] Verify image metadata persistence and camera associations through automated tests.

### Milestone 5D – Image Retrieval

**Status:** Completed

- [x] Implement image metadata lookup by image ID.
- [x] Implement image download from object storage.
- [x] Expose image retrieval through the VISP Server API.
- [x] Stream retrieved image bytes to clients.
- [x] Verify successful retrieval and error handling through automated tests.

### Milestone 5E – Image Retention

**Status:** Completed

- [x] Establish the initial image-saving behaviour.
- [x] Define and implement the initial image retention behaviour.
- [x] Verify that image storage and retention behave as expected.

**Outcome:** The platform stores and retrieves acquired images, and automatically removes expired image files while retaining their associated metadata.

## Milestone 6 – Inference Workflow and Messaging

**Objective:** Implement the Server-managed inference workflow, using RabbitMQ to communicate asynchronously with an independently executable Inference Engine. The Server is responsible for scheduling inference tasks, dispatching jobs, receiving results, managing task lifecycles, and persisting inference results and detections.

The Inference Engine implements a contract; it does not implement VISP. It must not access the VISP database or depend on the Server API. Its only integration points are RabbitMQ and S3-compatible File Storage.

### Milestone 6A – RabbitMQ Foundation and Configuration

**Status:** Completed

- [x] Add RabbitMQ configuration and environment variable validation.
- [x] Add RabbitMQ client dependency.
- [x] Implement initial RabbitMQ connection management.
- [x] Integrate RabbitMQ connection into Server startup and shutdown.
- [x] Verify Server connectivity using the configured RabbitMQ settings.
- [x] Verify connection cleanup when the Server shuts down.

### 6B – Messaging Contracts and Topology

**Status:** Completed

- [x] Define the inference job message contract.
- [x] Define the inference result message contract.
- [x] Define message identifiers and task correlation.
- [x] Define the initial RabbitMQ exchanges, queues, and bindings.
- [x] Implement job publishing.
- [x] Implement result consumption.
- [x] Implement message acknowledgement and rejection behaviour.
- [x] Verify that jobs and results can be exchanged using the defined contracts.

### 6C – Inference Task Database Operations

**Status:** Completed

- [x] Review the existing inference task and result schema against the intended workflow.
- [x] Implement the database operations required to create inference tasks.
- [x] Enforce the unique relationship between an image and a CameraSubscription.
- [x] Implement task retrieval and status updates.
- [x] Implement database operations required to persist inference results and detections.
- [x] Ensure task and result updates can be performed safely and consistently.
- [x] Add automated database tests for inference task and result operations.

### 6D – Inference Scheduling

- [x] Implement the Server-side inference scheduling workflow.
- [x] Identify active CameraSubscriptions and their associated subscriptions.
- [x] Evaluate each CameraSubscription against its inference schedule.
- [x] Select the latest available image for each due CameraSubscription.
- [x] Enforce the subscription's maximum image age (`max_image_age`).
- [x] Avoid creating tasks when no eligible image is available.
- [x] Prevent duplicate tasks for the same image and CameraSubscription.
- [x] Allow the same image to be used by different CameraSubscriptions.
- [x] Add automated tests for scheduling, image eligibility, and duplicate prevention.

**Status: Complete — December 2, 2026**

Implementation summary:

- Scheduling is triggered by successful image reception and database persistence.
- The Server retrieves active CameraSubscriptions for the camera, including Subscription and Model configuration and the latest inference task creation time.
- The latest available image is retrieved once per camera.
- Interval schedules use the creation time of the latest inference task, regardless of its lifecycle status.
- An assignment without previous task history is immediately due.
- A NULL `max_image_age` means no image age restriction.
- Eligible assignments produce pending inference tasks with immutable Subscription and Model snapshots.
- The database unique constraint on `(image_id, camera_subscription_id)` prevents duplicate tasks.
- Scheduling is evaluated independently for each assignment.

Tests completed:

- Schedule evaluation and interval boundary unit tests.
- Maximum image age unit tests, including NULL.
- PostgreSQL scheduling integration tests.
- Frame reception integration test verifying image storage, task creation, and configuration snapshots.
- Full project test suite: `go test ./...`.

RabbitMQ job publishing is intentionally outside this milestone and is addressed in 6E.

### 6E – Inference Job Dispatch

- [x] Connect the scheduling workflow to the messaging system.
- [x] Create inference jobs from eligible inference tasks.
- [x] Include the task identifier, model identifier (`model_id`), image reference, and required metadata in each job.
- [x] Publish inference jobs to RabbitMQ.
- [x] Track task dispatch state.
- [x] Handle publishing failures without losing inference tasks.
- [x] Ensure pending tasks can be identified for subsequent dispatch.
- [x] Add automated tests for job creation, publishing, and dispatch failure scenarios.

**Status: Complete — December 2, 2026**

**Implementation Notes:**

- The image-reception workflow invokes inference scheduling and passes newly created tasks directly to the dispatch operation.
- The Server retrieves image references from PostgreSQL using the task's image ID. Image references are cached within each dispatch operation when multiple tasks share an image.
- Inference jobs contain the task ID, model ID, and image reference.
- Jobs are published to the durable direct exchange `visp.inference.jobs`, using the model ID as the routing key.
- The task ID is included as the RabbitMQ correlation ID.
- Messages use persistent delivery mode and JSON content type.
- RabbitMQ publisher confirmations are enabled. The dispatch operation waits for confirmation before updating the task to `submitted`.
- Successfully published tasks have their status updated to `submitted`, with `submitted_at` recorded.
- Tasks are persisted in PostgreSQL with `pending` status before dispatch. Publishing failures do not remove or lose these task records.
- Pending tasks remain identifiable through their persisted status and the existing status/creation-time database index.
- Dispatch processes tasks sequentially. A failure stops the current dispatch operation; tasks already submitted remain submitted, while subsequent tasks remain pending.
- Scheduling and dispatch errors are logged without rejecting an image that has already been successfully persisted.
- Pending tasks remain identifiable through their persisted status and the existing status/creation-time database index. Automatic redispatch and recovery of pending tasks are not implemented.

**Initial Queue Configuration:**

- The VISP Server owns initialization of model-specific inference job queues.
- The initial implementation declares a durable queue for a temporary, fixed Model ID.
- Queue naming follows `visp.inference.jobs.<model_id>`.
- Queue binding uses the Model ID as its routing key.
- Database-backed model discovery is deferred until Model management is implemented.

**Verification:**

- RabbitMQ publisher confirmation integration tests.
- Model-specific queue declaration and binding tests.
- Server dispatch initialization integration tests.
- Successful dispatch of multiple tasks referencing the same image.
- Verification of published job payloads and task lifecycle updates.
- Tests for empty task lists, unavailable publishers, and unavailable images.
- Frame-reception integration test covering scheduling, dispatch, RabbitMQ delivery, and task submission.
- Full project test suite: `go test ./...` passed.

Automatic retry and recovery are deferred to Punch Item 5. The initial implementation does not automatically redispatch pending tasks or resolve uncertain publication outcomes.

### 6F – Inference Result Reception and Persistence

- [x] Implement asynchronous result reception from RabbitMQ.
- [x] Correlate received results with their inference tasks.
- [x] Validate incoming result messages.
- [x] Handle successful inference results, including results containing zero detections.
- [x] Persist inference result metadata.
- [x] Persist individual detection records.
- [x] Update the associated inference task lifecycle status.
- [x] Ensure result persistence is transactional and consistent.
- [x] Prevent duplicate result processing when messages are delivered more than once.
- [x] Acknowledge messages only after successful processing or an explicitly handled failure.
- [x] Add automated tests for result reception, validation, persistence, and duplicate delivery.

**Status: Complete — December 3, 2026**

**Implementation Notes:**

- The Server initializes an inference result consumer using the durable RabbitMQ exchange and queue `visp.inference.results`.
- The consumer receives inference results asynchronously, decodes their JSON payloads, and makes each delivery available to the Server for processing.
- The Server validates that each result contains a task identifier and that the AMQP correlation ID matches the result's task ID.
- Successful inference results are persisted in PostgreSQL, including result metadata and individual detection records.
- Results containing zero detections are supported and persisted with a detection count of zero.
- Result persistence and the associated inference task lifecycle update are performed transactionally.
- Successfully persisted results cause the associated inference task to transition to `completed`.
- Duplicate results are identified using the database's unique result constraint. An already-persisted result is treated as a handled duplicate and is acknowledged without creating additional records.
- Invalid message payloads and invalid task correlation are rejected without requeue.
- Messages are acknowledged only after successful persistence or recognition of an already-persisted result. Other persistence failures return an error without acknowledging the delivery, allowing RabbitMQ to redeliver it after the consumer channel is closed.
- The result consumer is integrated into Server startup and shutdown.

**Verification:**

- Unit tests for inference result validation, including missing and mismatched task and correlation identifiers.
- PostgreSQL integration tests for successful result persistence, detection persistence, and task lifecycle updates.
- PostgreSQL integration test for results containing zero detections.
- Tests verifying unsupported result statuses do not complete the associated task or persist a result.
- Test verifying database failures do not result in a completed task.
- RabbitMQ consumer integration tests covering result delivery, message decoding, acknowledgement, rejection, and redelivery.
- Server-level RabbitMQ and PostgreSQL integration test covering asynchronous result reception, result persistence, detection persistence, and task completion.
- Duplicate-delivery integration test verifying that publishing the same result twice does not create duplicate result records or detections.
- Sentinel result verification confirming the consumer progresses beyond the duplicate delivery and continues processing subsequent messages.
- Full project test suite: `go test ./...` passed.

**Milestone 6F is complete.** Result reception, validation, persistence, and message acknowledgement behaviour are implemented and verified. Failed inference results are handled in Milestone 6G.

### 6G – Failure Handling

- [x] Handle unsuccessful inference results reported by the Engine.
- [x] Read optional failure details from the RabbitMQ `failure_reason` header.
- [x] Log the failed task ID and failure reason.
- [x] Mark the corresponding inference task as `failed`.
- [x] Acknowledge failed result messages after successfully updating the task.
- [x] Preserve existing successful-result handling.
- [x] Preserve RabbitMQ redelivery behaviour when result processing fails before acknowledgement.
- [x] Add automated tests for unsuccessful results, failure headers, task status updates, message acknowledgement, and redelivery.

**Status: Complete — December 3, 2026**

**Implementation Notes:**

- When the Engine reports an unsuccessful inference result, the Server reads the optional `failure_reason` RabbitMQ header.
- The Server logs the task ID and failure reason.
- The corresponding inference task is marked as `failed`.
- The RabbitMQ message is acknowledged after the failure has been successfully handled.
- If processing fails before acknowledgement, RabbitMQ retains its normal unacknowledged-message redelivery behaviour.

**Scope Decisions:**

- No automatic retries.
- No retry counters or retry-related database migrations.
- No retry intervals or scheduling.
- No inference task timeout detection.
- No automatic recovery or redispatch of pending or failed tasks.
- No comprehensive distributed failure-recovery mechanisms.

Deferred: See Punch Item 5 — Inference Task Retry and Automatic Recovery.

### 6H – Inference Workflow Integration Testing

**Status: Complete — December 7, 2026**

- [x] Verify RabbitMQ connectivity and message exchange.
- [x] Run the VISP Server and a separate Inference Engine process together.
- [x] Verify inference job publication and consumption.
- [x] Verify inference results are returned through RabbitMQ.
- [x] Verify results and detections are persisted in PostgreSQL.
- [x] Verify task lifecycle transitions through the integration workflow.
- [x] Verify the Server and Engine operate as separate processes.

**Verification Notes:**

- The end-to-end workflow was verified using the VISP Server and a separate deterministic Banana Engine test process.
- The Banana Engine consumed inference jobs from the model-specific RabbitMQ queue and published deterministic successful results, including results containing zero detections.
- The integration exercised image reception and storage, inference task scheduling, RabbitMQ job dispatch, result publication, result consumption, and PostgreSQL persistence.
- The Banana Engine was an integration test harness, not the production Inference Engine.
- The Banana Engine did not retrieve images from S3-compatible File Storage, load a computer vision model, or perform actual image inference.
- Production image retrieval and computer vision model execution remain part of Milestone 7.

### Milestone 6 Completion Criteria

- [x] The Server independently schedules inference according to active CameraSubscription schedules.
- [x] The Server selects eligible images based on `max_image_age`.
- [x] Inference jobs are dispatched asynchronously through RabbitMQ.
- [x] The messaging contracts support communication with an independently executable Inference Engine.
- [x] The Server receives, validates, and persists inference results and detections.
- [x] Task lifecycle transitions and unsuccessful inference results are handled.
- [x] Duplicate task and result handling are implemented.
- [x] The Server and separate Banana Engine integration workflow is verified.
- [x] Automated project tests pass.

**Documentation:** The Milestone 6 implementation decisions and integration behaviour are recorded in this milestone. The formal interfaces and integration contracts between the VISP Server, RabbitMQ, Inference Engine, and S3-compatible File Storage will be consolidated into the architecture and API documentation in a subsequent documentation pass.

**Outcome:** The initial Server-managed inference workflow is implemented and verified using a separate deterministic messaging test process. Production Inference Engine implementation and integration remain part of Milestone 7.

## Milestone 7 – Inference Engine

**Status**: Completed Nov 16, 2026

**Objective:** Implement the initial independent Python-based Inference Engine, adhering to the messaging and storage contracts established by VISP.

### Milestone 7A – Setup and Config

**Objective:** Establish bare-bones Inference Engine setup and configuration.

- Package structure and testing already initiated in the Banana Inference Engine step will be reused and expanded.
- Configuration will be supplied to the Engine, but only hard-coded values will be used for this step.

- [x] Establish the independent Inference Engine application.
- [x] Implement configuration for RabbitMQ.
- [x] Implement configuration for Seaweed (S3-compatible) File Storage.
- [x] Implement configuration for the Engine.
- [x] Deploy the Inference Engine with supplied configuration.
- [x] Document the Inference Engine component architecture in its README.

- [x] Establish uv as the Python project and dependency manager.
- [x] Migrate existing dependencies from requirements.txt into pyproject.toml.
- [x] Generate and maintain uv.lock.
- [x] Configure pytest, Ruff, and Pyright.
- [x] Migrate existing Banana Inference Engine tests into the VISP test suite.
- [x] Resolve test failures and Ruff/Pyright issues in the migrated tests and supporting code.
- [x] Verify the test suite passes pytest, Ruff, and Pyright.

### Milestone 7B – Messaging

**Objective:** Verify and expand the messaging implementation started for the Banana Inference Engine.

- [x] Establish connection to RabbitMQ with supplied configuration.
- [x] Consume inference jobs using the defined messaging contract.
- [x] Format inference results according to the defined result contract.
- [x] Publish inference results through RabbitMQ.

### Milestone 7C – S3 Resource Fetch

**Objective:** Establish a storage package that uses supplied Seaweed (S3-compatible storage) configuration to retrieve images based on the supplied image reference.

- [x] Establish connection to Seaweed with supplied configuration.
- [x] Retrieve input images directly from S3-compatible File Storage using the supplied image reference.
- [x] Manage the retrieved image resource throughout inference processing.
- [x] Supply the image resource to Engine execution.

### Milestone 7D – Model Selection

**Objective:** Select the initial computer vision model and establish its requirements for integration into the Inference Engine.

- [x] Evaluate and select the initial computer vision model.
- [x] Identify required dependencies and runtime.
- [x] Identify model artifacts and configuration requirements.
- [x] Identify any required adjustments to the Python package structure.

### Milestone 7E – Inference Engine

**Objective:** Implement the Inference Engine package around the selected model. The Engine will load and operate a single model according to its supplied configuration.

- [x] Establish the Engine package for the selected model.
- [x] Load the model using the supplied configuration.
- [x] Implement inference execution.
- [x] Integrate image resources from Milestone 7C.
- [x] Format inference results according to the established result contract.
- [x] Report Engine health and processing status.
- [x] Verify that the Engine operates without access to the VISP database or direct dependency on the VISP Server API.

**Outcome:** Inference jobs can be processed independently by the Python Inference Engine, with results returned to the VISP Server through the established messaging contract.

### Milestone 7F - Inference Application Close Out

- [x] Implement appropriate message acknowledgement and processing failure behaviour.
- [x] Implement appropriate error handling for missing image
- [x] Implement processing failure handling and appropriate message acknowledgement.

**Outcome:** Verified acquisition, image persistence, task scheduling, RabbitMQ delivery, inference, result publishing, result consumption and database persistence.

## Milestone 8 – Historical Inference Retrieval

**Objective:** Implement the retrieval and presentation of persisted inference results and detections through the VISP Server API.

Deliverables:

- [x] Implement standard inference result retrieval.
- [x] Implement detailed inference result retrieval, including associated detections and metadata.
- [x] Implement detection queries by camera, time range, object class, and confidence.
- [x] Implement retrieval of images associated with inference results.
- [x] Handle images that are no longer physically available in File Storage.
- [x] Ensure historical result and detection queries preserve the relationships between cameras, images, CameraSubscriptions, inference tasks, and results.
- [x] Verify historical data retrieval alongside image retention behaviour.
- [x] Add automated tests for result retrieval, detection filtering, and unavailable images.

**Outcome:** VISP can query and retrieve historical inference results, detections, and associated images through its API.

## Interregnum Engineering Cleanup and Stabilization
**Completed**
Following implementation of the initial server functionality, a dedicated cleanup and stabilization effort was undertaken to improve code quality, consistency, and maintainability.

Work included:
- Reviewed and standardized automated tests across the project.
- Consolidated test setup, fixtures, and cleanup conventions.
- Refactored oversized tests and improved test organization.
- Reviewed package responsibilities and organization.
- Established supporting package documentation.
- Reviewed image retention and availability behaviour and expanded automated verification.
- Addressed outstanding implementation and documentation punch items.
Outcome: Improved consistency and maintainability across the codebase, with the server test suite reviewed and passing.

- [x] Punch 6 - RTSP Camera Reconnection and Recovery
- [x] Punch 7 - Test Suite Review and Standardization
- [ ] Punch 8 - Package Organization and Documentation - in progress
- [ ] Punch 9 - Image Retention and Availability Verification

## Milestone 9 – Integration and Initial Deployment

**Objective:** Validate the complete VISP platform against the initial-release requirements and prepare the initial deployment.

### 9A – Deployment Configuration

- [ ] Implement the Compose-compatible deployment configuration.
- [ ] Configure the independent platform components and supporting services.
- [ ] Configure environment variables and service connectivity.
- [ ] Configure persistent storage for PostgreSQL, RabbitMQ, and SeaweedFS.
- [ ] Verify the deployment on a Linux environment.
- [ ] Verify that each platform component runs as a separate process with independent lifecycle management.

### 9B – Component Integration

- [ ] Integrate Camera Acquisition, VISP Server, Inference Engine, RabbitMQ, PostgreSQL, and SeaweedFS.
- [ ] Verify communication between independent components through their defined interfaces.
- [ ] Verify component startup and shutdown.
- [ ] Verify that the VISP Server and Inference Engine operate independently.
- [ ] Verify that the deployed configuration preserves the established component boundaries.

### 9C – End-to-End Workflow Verification

- [ ] Verify camera configuration retrieval and RTSP connectivity.
- [ ] Verify image acquisition and frame submission.
- [ ] Verify image storage and metadata persistence.
- [ ] Verify inference scheduling and task creation.
- [ ] Verify inference job dispatch through RabbitMQ.
- [ ] Verify image retrieval by the Inference Engine.
- [ ] Verify inference execution and result publication.
- [ ] Verify result persistence and task lifecycle updates.
- [ ] Verify historical result, detection, and image retrieval through the VISP Server API.
- [ ] Verify the complete camera-to-inference-to-result workflow using the deployment configuration.

### 9D – Failure and Restart Verification

- [ ] Test component restart scenarios.
- [ ] Test behaviour when individual components or supporting services become unavailable.
- [ ] Verify component health reporting and operational status.
- [ ] Verify expected RabbitMQ message delivery and acknowledgement behaviour following interruptions.
- [ ] Verify inference task and result consistency following failures.
- [ ] Verify database and image storage persistence across component and service restarts.
- [ ] Verify expected behaviour when an acquired image is no longer available in File Storage.

### 9E – Initial Release Requirements Verification

- [ ] Verify camera registration and management through the VISP Server API.
- [ ] Verify camera connectivity and acquisition status reporting.
- [ ] Verify automatic RTSP reconnection and recovery.
- [ ] Verify configurable per-camera image acquisition intervals and H.265/HEVC stream support.
- [ ] Verify subscription and CameraSubscription management.
- [ ] Verify subscription-driven inference scheduling and image eligibility.
- [ ] Verify inference processing and result handling.
- [ ] Verify historical inference, detection, and associated image retrieval.
- [ ] Verify referential integrity and historical configuration preservation.
- [ ] Verify image and metadata retention behaviour.
- [ ] Verify the remaining initial-release non-functional requirements.

### 9F – Installation and Operational Documentation

- [ ] Document installation and deployment prerequisites.
- [ ] Document deployment configuration and environment variables.
- [ ] Document startup and shutdown procedures.
- [ ] Document the operation of individual platform components.
- [ ] Document platform interfaces and service dependencies.
- [ ] Document the initial deployment configuration.
- [ ] Record integration and initial-release verification results.

**Completion Criteria:**
- [ ] All platform components are integrated and operate using the deployment configuration.
- [ ] The complete camera-to-inference-to-result workflow has been successfully verified.
- [ ] Component restart and failure scenarios have been tested.
- [ ] Initial-release functional and non-functional requirements have been verified.
- [ ] Outstanding initial-release requirements have been implemented and verified.
- [ ] Installation, configuration, and operational documentation is complete.

**Outcome:** A functional initial VISP deployment capable of acquiring images from network cameras, processing them through a computer vision model, and retrieving historical inference results and associated images through the VISP Server API.

---

## Milestone Tracking

Milestones should be marked complete only when their deliverables have been implemented and verified.

Additional milestones may be introduced as the project evolves. Changes to the implementation sequence or scope should be reflected here.
