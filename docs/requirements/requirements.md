# VISP — System Requirements

## 1. Purpose

This document defines the functional and non-functional requirements for the Vision Industrial Systems Platform (VISP).

The requirements translate the project scope and architecture into implementable, verifiable statements. Each requirement has a unique identifier to support traceability through design, implementation, testing, and future project reviews.

## 2. Initial Release Scope

The initial release demonstrates an end-to-end industrial computer vision workflow, from camera registration and image acquisition through inference processing, storage, and historical data retrieval.

The initial workflow is:

1. An administrator registers an RTSP camera.
2. VISP establishes and maintains a connection to the camera.
3. The Camera Acquisition component acquires images at the configured interval.
4. Acquired images are submitted to the VISP Server and stored.
5. The Server evaluates active camera-subscription assignments and schedules eligible inference tasks.
6. Inference jobs are delivered asynchronously to the Inference Engine.
7. The Engine processes the images using a predefined detection model and returns results.
8. The Server persists inference results and makes historical data available through the API.

The initial release is backend/API focused. A web dashboard is outside the initial release scope.

The initial release does not include model training, direct industrial process control, or automated operator decision-making.

## 3. Functional Requirements

### 3.1 Camera Management

**FR-001 — Camera Registration**

The system shall allow an administrator to manually register an RTSP camera by providing:

- Camera name.
- RTSP connection URL.
- Optional description.
- Enabled or disabled status.

**FR-002 — Camera Management**

The system shall allow an administrator to view and modify registered camera configurations.

The system shall support removing cameras from active use while preserving configuration records required by existing historical data and references.

**FR-003 — Camera Connectivity Monitoring**

The system shall maintain and expose the reported connectivity status of registered cameras.

The system shall report camera connection and disconnection events through the Camera Acquisition component. The Server shall expose the latest available camera status through the API.

The system shall also provide an indication of Camera Acquisition component availability through its heartbeat mechanism.

**FR-004 — Automatic Camera Reconnection**

The Camera Acquisition component shall automatically attempt to re-establish an RTSP connection when a camera becomes disconnected or its stream becomes unavailable.

Reconnection attempts shall continue until the connection is restored or the camera is no longer configured for acquisition.

### 3.2 Video Acquisition

**FR-005 — Configurable Frame Acquisition**

The system shall acquire images from connected camera streams at a configurable interval.

The initial release shall support H.265/HEVC RTSP streams.

**FR-006 — Camera Acquisition Configuration**

The system shall allow the acquisition interval to be configured independently for each camera.

The acquisition interval shall determine how frequently images are acquired. It shall be independent of the inference schedule configured for camera subscriptions.

### 3.3 Inference Processing

**FR-007 — Object Detection**

The system shall process eligible acquired images using a predefined object detection model.

The initial release shall use a configured model. Model creation, training, and general model-management capabilities are outside the initial release scope.

**FR-008 — Inference Result Handling**

The VISP Server shall receive inference results asynchronously from the Inference Engine.

The Engine shall report one of two result outcomes:

- `completed` — inference processing completed successfully.
- `failed` — inference processing failed.

For completed results, the Server shall persist the result and its associated detections.

For failed results, the Server shall record the task as failed and log the available failure information. A failed Engine outcome shall not be persisted as a completed inference result.

**FR-009 — Subscription-Driven Inference Scheduling**

The VISP Server shall evaluate active camera-subscription assignments after a newly acquired image has been successfully received and persisted.

For each active assignment, the Server shall determine whether an inference task is due according to its configured inference schedule.

The initial release shall support interval-based inference schedules. The configured interval shall represent the minimum time between task creations for the assignment.

When an assignment is due, the Server shall:

1. Identify the latest available image for the camera.
2. Confirm that the image satisfies the assignment's configured maximum image age, if one is specified.
3. Create an inference task using the eligible image and the model assigned to the subscription.
4. Prevent the creation of duplicate tasks for the same image and camera-subscription assignment.

If no maximum image age is configured, the image shall not be rejected based on age.

The same acquired image may be used by more than one camera-subscription assignment.

The system shall not require every acquired image to be submitted for inference. Image acquisition and inference scheduling shall remain independent processes.

### 3.4 Data Management

**FR-010 — Detection Result Storage**

The system shall persist completed inference results and their associated detections.

Detection records shall include:

- Object class identifier.
- Object class name.
- Confidence value.
- Bounding box coordinates and dimensions.

Inference results shall retain the information necessary to identify the originating inference task and its associated camera and image.

**FR-011 — Acquired Image Storage**

The system shall store successfully submitted acquired images independently of whether inference produces any detections.

Image files shall be stored in the configured S3-compatible object storage system. Image metadata and object references shall be stored in the database.

The system shall maintain the availability status of stored image files.

The system shall apply the configured image retention period to stored image files. When an image file is removed through retention processing, its associated metadata and historical inference records shall remain available.

The system shall not require an image file to remain available indefinitely for its historical inference metadata to be retained.

### 3.5 Data Retrieval and API

**FR-012 — Historical Detection Queries**

The system shall provide API functionality to retrieve historical detection records using supported query filters, including:

- Camera.
- Date and time range.
- Object class.

**FR-013 — Detection Details**

The system shall provide API functionality to retrieve detailed information about an inference result, including:

- Inference result information.
- Associated camera information.
- Inference timestamp.
- Detection records.
- Associated acquired image, when the image file remains available.

The API shall distinguish between image metadata and the availability of the underlying image file.

**FR-014 — API Access to VISP Functionality**

The system shall provide API endpoints for:

- Camera management.
- Camera connectivity status.
- Image submission and retrieval.
- Historical inference result retrieval.
- Detection detail retrieval.

The initial release shall be operable through API requests and command-line tools. A web-based dashboard is outside the initial release scope.

## 4. Non-Functional Requirements

### 4.1 Architecture and Scalability

**NFR-001 — Component Separation**

The VISP Server and Inference Engine shall operate as separate components with defined interfaces.

The components shall be independently executable. They may initially operate on the same Linux machine while retaining the ability to be deployed separately.

**NFR-002 — Asynchronous Messaging**

The system shall use asynchronous messaging to communicate inference jobs from the VISP Server to the Inference Engine and inference results from the Engine to the Server.

RabbitMQ shall provide the messaging infrastructure for the initial release.

The messaging architecture shall decouple inference execution from the Server's request and acquisition workflows.

**NFR-003 — Inference Failure Handling**

The system shall handle unsuccessful inference outcomes without leaving the associated task incorrectly marked as successfully completed.

When the Engine reports a failed outcome, the Server shall:

- Record the task as failed.
- Log the task identifier and available failure reason.
- Acknowledge the result message after the failure has been successfully handled.

The initial release shall not implement application-level inference retries, retry scheduling, or automatic task recovery.

**NFR-004 — Task and Result Consistency**

Each inference task shall have a unique identifier.

The system shall prevent duplicate inference results from being persisted for the same task.

Repeated delivery of a result message shall not create duplicate persisted result or detection records.

The system shall maintain consistent task and result states when processing inference results.

### 4.2 Security

**NFR-005 — Secure Credential Storage**

Camera connection credentials shall be encrypted at rest.

Encryption keys shall be provided separately from the stored encrypted credentials and shall not be stored alongside the ciphertext.

Camera credentials shall not be exposed through API responses, application logs, or error messages.

Credentials shall only be decrypted when required to establish camera connections.

**NFR-006 — API Authentication**

Protected API endpoints shall require authentication.

Unauthenticated requests to protected endpoints shall be rejected.

The system shall support an administrator account with the permissions necessary to manage cameras and access system functionality.

Authentication credentials shall be stored securely.

**NFR-007 — API Transport Security**

Production API communication shall use HTTPS.

The system shall support the configuration of the certificates required for HTTPS operation.

Unencrypted HTTP may be used for local development and testing environments.

### 4.3 Performance

**NFR-008 — Inference Response Time**

Under normal operating conditions, the system shall target an inference response time of no more than two seconds between submission of an inference job and receipt of its corresponding result.

Performance verification shall consider the operating environment, image characteristics, model, and workload under which the measurement is taken.

### 4.4 Resource Management

**NFR-009 — Resource Monitoring**

The system shall provide sufficient resource-usage information to identify potential processing bottlenecks.

Monitoring shall include, where available:

- CPU utilization.
- Memory utilization.
- GPU utilization.
- GPU memory utilization.

### 4.5 Operations and Maintainability

**NFR-010 — Structured Logging**

The system shall produce structured application logs containing, as applicable:

- Timestamp.
- Severity.
- Component.
- Relevant operation or task identifier.
- Error and failure information.

Logs shall not expose credentials or other sensitive configuration values.

**NFR-011 — Linux Support**

The initial release shall support deployment and operation in a Linux environment.

**NFR-012 — Automated Testing**

The system shall include automated tests appropriate to its components and functionality.

Testing shall cover, as applicable:

- Unit-level component behaviour.
- Database integration.
- Object storage integration.
- Messaging integration.
- Camera connectivity and reconnection.
- Inference task scheduling and dispatch.
- Inference result processing and failure handling.
- Data storage and retrieval.

**NFR-013 — Maintainability**

The system shall use modular components and defined interfaces to support maintenance, testing, and future extension.

Component responsibilities shall remain sufficiently separated to avoid unnecessary dependencies between acquisition, server, messaging, inference, database, and file storage functionality.

## 5. Future Requirements

The following capabilities are outside the initial release scope and may be considered for future development:

- Automated camera discovery and bulk registration.
- Continuous video recording and storage.
- Configurable image and video recording policies beyond the initial image retention behaviour.
- General model selection
