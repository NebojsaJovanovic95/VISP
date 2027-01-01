# Package References

## Entry Points

### Camere Acquisition

cmd/camera-acquisition/main.go

### Visp Server

cmd/visp-server/main.go

### Inference Engine

inference-engine/inference_engine/main.py

## Inference Engine Component

inference-engine/inference_engine

| Component | Source files                            | Test files                                                                                                                    |
| --------- | --------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| Config    | `config.py`                             | `test_config.py`                                                                                                              |
| Engine    | `engine.py`                             | `test_engine.py`                                                                                                              |
| Messaging | `messaging.py`, `jobs.py`, `results.py` | `test_jobs.py`, `test_jobs_integration.py`, `test_messaging_integration.py`, `test_results.py`, `test_results_integration.py` |

## Acquisition Package

### Production Files (`internal/acquisition`)

Responsible for retrieving camera configurations from the VISP Server,
connecting to configured RTSP streams, acquiring video frames, and
submitting frames and camera status updates to the Server.

| File | Responsibility |
|---|---|
| `acquisition.go` | Component startup and acquisition orchestration |
| `camera.go` | RTSP camera connection and stream reception |
| `client.go` | HTTP communication with the VISP Server |
| `stream.go` | RTP packet processing and H.265 stream assembly |
| `h265_decoder.go` | H.265 decoding through FFmpeg and RGBA conversion |

```mermaid
flowchart TD
    A[Start Acquisition] --> B[Load Configuration]
    B --> C[Fetch Camera Configurations from Server]

    C --> D[Start Heartbeat]
    C --> E[Start Frame Submission Worker]
    C --> F[Connect to Active Cameras]

    subgraph Camera
        F --> G[Connect to RTSP Stream]
        G --> H[Receive RTP Packets]
        H --> I[Assemble H.265 Access Units]
        I --> J[Decode Frames to RGBA]
        J --> K{Acquisition Interval Elapsed?}
        K -- Yes --> L[Submit Frame to Queue]
        K -- No --> H
        L --> H
    end

    E --> M[Submit Frames to Server]
    L --> E

    D --> N[Send Heartbeat to Server]
    G --> O[Report Camera Status to Server]

    M --> P[Server Stores Image]
    N --> Q[Server Tracks Acquisition Health]
    O --> Q

    P --> R[Shutdown]
    Q --> R
```

### Client

| fucntion Name | Purpose | Description |
|---|---|---|
| ListCameras | sends request to `/api/cameas` | |
| SubmitFrame | sends post to `/api/frame` | |
| SendHeartbeat | sends post to `/api/heartbeat` | The Acuisition is Alive |
| SendCameraStatus | sends post to `/api/cameras/{camera_id}/status` | Per camera -> Camera is Alive |

## Config

- config.go
- config_test.go

## Database

- camera_subscription.go
- camera_subscription_test.go
- database.go
- database_test.go
- inference_result.go
- inference_result_test.go
- inference_task.go
- inference_task_test.go
- integration_test_helpers_test.go
- latest_image_test.go

## Messaging

- inference_job.go
- inference_job_publisher.go
- inference_job_publisher_test.go
- inference_job_test.go
- inference_result_consumer.go
- inference_result_consumer_test.go
- inference_result.go
- inference_result_test.go
- rabbitmq.go
- rabbitmq_test.go

## Server Package Inventory

**Package:** `internal/server`

The server package implements the VISP HTTP API and coordinates the server-side inference workflow. It handles incoming camera requests, image storage and retrieval, inference scheduling and messaging, historical result retrieval, and image retention.

### Operational Flows

#### Inference Flow

```mermaid
flowchart TD
    A["frames.go<br/>receiveFrameHandler"] --> B["inference_scheduler.go<br/>scheduleInferenceForCamera"]

    subgraph S["inference_scheduler.go"]
        B --> C["buildInferenceTaskSnapshots"]
        C --> D["isInferenceDue"]
        C --> E["isImageWithinMaxAge"]
        D --> F{"Due and eligible?"}
        E --> F
        F -->|Yes| G["Create inference tasks<br/>in PostgreSQL"]
        F -->|No| H["Skip assignment"]
        G --> I["isDuplicateInferenceTaskError"]
    end

    I --> J["inference_dispatch.go<br/>dispatchInferenceTasks"]

    subgraph D["inference_dispatch.go"]
        J --> K["initializeInferenceJobDispatch<br/>(startup initialization)"]
        K --> L["Publish inference jobs to RabbitMQ"]
        L --> M{"Publisher confirmation?"}
        M -->|Success| N["Mark task submitted"]
        M -->|Failure| O["Log publication failure"]
    end

    subgraph R["inference_results.go"]
        P["initializeInferenceResultConsumer<br/>(startup initialization)"] --> Q["runInferenceResultConsumer"]
        Q --> R1["validateInferenceResult"]
        R1 --> R2{"Valid result?"}
        R2 -->|No| R3["Reject / Nack message"]
        R2 -->|Yes| R4["persistInferenceResult"]
        R4 --> R5{"Inference outcome"}
        R5 -->|Completed| R6["Persist result and detections<br/>Complete task"]
        R5 -->|Failed| R7["inferenceFailureReason<br/>Mark task failed"]
        R6 --> R8["Acknowledge message"]
        R7 --> R8
    end

    N --> X["Inference Engine processes job"]
    X --> Y["Publishes result to RabbitMQ"]
    Y --> Q
```

```mermaid
flowchart TD
  A[Client submits GET /api/detections with filters]

  subgraph Server
      B[Parse URL and build DetectionQuery]
    subgraph DetectionsResponse
      C[Build detectionsResponse]
      D[Detection records]
      E[Unique image references]
      end
  end

  subgraph Database
      G[ListDetections]
      H[Return matching DetectionRecords]
      G --> H
  end


  F[Return JSON response]

  A --> B
  B --> G
  H --> C
  C --> F
```

#### Retention Flow

```mermaid
flowchart TD
    B[RunImageRetentionScheduler] --> C

    subgraph R[RunImageRetention]
        C[db.ListImagesEligibleForRetention] --> D[For each eligible image]
        D --> E[storage.Delete]
        E --> F{Deleted?}
        F -->|Yes| G[db.MarkImageUnavailable]
        F -->|No| H[Log error]
    end
```

### Production Files

| File | Responsibility |
|---|---|
| `server.go` | Server construction and lifecycle, HTTP server startup, route registration, health endpoint, heartbeat endpoint, and camera status endpoint. |
| `middleware.go` | HTTP request logging middleware. Records request method, path, response status code, and duration. Applied globally to the router. |
| `cameras.go` | Camera listing endpoint and camera response representation. |
| `frames.go` | Frame upload endpoint, multipart request parsing, metadata validation, and image validation. |
| `images.go` | Image response representation, image metadata retrieval, image query parsing, and individual image retrieval. |
| `detections.go` | Detection query parsing, detection response construction, and historical detection retrieval. Includes associated image references in the response. |
| `inference_scheduler.go` | Determines when inference is due, checks image eligibility and age, builds immutable task configuration snapshots, and schedules inference tasks for cameras. |
| `inference_dispatch.go` | Initializes the inference job publisher and dispatches pending inference tasks to RabbitMQ. |
| `inference_results.go` | Initializes and runs the inference result consumer, validates incoming results, persists successful results, and handles failed inference tasks. |
| `retention.go` | Identifies expired images, deletes their stored files, updates database availability, and runs the periodic image retention scheduler. |

### Test Files

| File | Coverage |
|---|---|
| `server_test.go` | Health, camera listing, heartbeat, and camera status handlers/routes. |
| `middleware_test.go` | HTTP request logging middleware. |
| `frames_test.go` | Frame upload handler, multipart parsing, metadata validation, and image validation. |
| `images_test.go` | Image response construction and image query parsing. |
| `detections_test.go` | Detection response construction and detection query parsing. |
| `historical_retrieval_integration_test.go` | Integration tests for image and detection retrieval endpoints. |
| `inference_scheduler_test.go` | Inference scheduling interval and maximum image age logic. |
| `retention_test.go` | Image retention execution. |

## Storage

| Function          | Description                                                                                                                                |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `New`             | Creates an S3-compatible storage client and verifies connectivity to the configured bucket.                                                |
| `CheckConnection` | Verifies access to the configured storage bucket.                                                                                          |
| `Upload`          | Uploads an object to storage and returns its object key as the reference.                                                                  |
| `Download`        | Retrieves an object from storage and returns its contents as an `io.ReadCloser`. Returns `ErrObjectNotFound` if the object does not exist. |
| `Delete`          | Deletes an object from storage and verifies that it no longer exists. Returns an error if deletion fails or the object remains.            |

`ErrObjectNotFound` is a package-level error representing an object that does not exist in storage.
