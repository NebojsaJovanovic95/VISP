# Implementation Reference

This document outlines how architecture is actually implemented.

### Legend
- 😀 - self explanatory
- ❗ - unclear
- 📄 - consult architecture
- 🤖 - consult the AI
- 💻 - consult code implemented

## System

```mermaid
flowchart TD
    CA[Camera Acquisition] <-->|HTTP| S[VISP Server]
    S <-->|PostgreSQL| DB[(PostgreSQL)]
    S <-->|S3 API| FS[(SeaweedFS)]
    S <-->|RabbitMQ| RMQ[RabbitMQ]
    RMQ <-->|Jobs and Results| IE[Inference Engine]
    IE <-->|S3 API| FS
```

## Database

Postgres is used for database

### Current Schema

#### Cameras

Camera defines a camera mate:
- camera_name - 😀
- rtsp_url - used to connect to the camera
- location - where the camera is physically located
- description - 😀
- status - is it intended to be on
- acquisition_interval - how often should acquisition instance take a snapshot and send to server

```sql
-- Cameras registered with VISP.
CREATE TABLE cameras (
  camera_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  camera_name TEXT NOT NULL,
  rtsp_url TEXT NOT NULL,
  location TEXT,
  description TEXT,
  status TEXT NOT NULL,
  acquisition_interval INTERVAL NOT NULL CHECK (acquisition_interval > INTERVAL '0 seconds')
);
```

#### Models

Model defines:
- model_name - just to put a name on it
- model_reference - uri of the actual model artifact
- model_type - currently unused; there for future flexibility
- version - currently unused; later utility when models get updated
- status - label inactive instead deleting the db record

```sql
-- Models managed by VISP.
CREATE TABLE models (
  model_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  model_name TEXT NOT NULL,
  model_reference TEXT NOT NULL,
  model_type TEXT NOT NULL,
  version TEXT NOT NULL,
  status TEXT NOT NULL
);
```

#### Subscriptions

Subscription defines:
- what model it goes to
- on what schedule
- what is the saving policy
- oldest allowable image

```sql
-- Defines how a model is applied.
CREATE TABLE subscriptions (
  subscription_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  subscription_name TEXT NOT NULL,
  model_id UUID NOT NULL REFERENCES models(model_id) ON DELETE RESTRICT,
  inference_schedule JSONB NOT NULL,
  saving_policy JSONB NOT NULL,
  status TEXT NOT NULL,
  max_image_age INTERVAL
);
```

#### Camera Subscriptions

Many to many linking table between Cameras and Subscriptions.

- `camera_id` - which camera
- `subscription_id` - which subscription
- `status` - disable to unsubscribe avoids deleting records
- there can be only one camera to subscription link

```sql
-- Assigns subscriptions to cameras.
CREATE TABLE camera_subscriptions (
  camera_subscription_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  camera_id UUID NOT NULL REFERENCES cameras(camera_id) ON DELETE RESTRICT,
  subscription_id UUID NOT NULL REFERENCES subscriptions(subscription_id) ON DELETE RESTRICT,
  status TEXT NOT NULL,

  CONSTRAINT uq_camera_subscription UNIQUE (camera_id, subscription_id)
);
```

#### Images

Image defines:

- `image_reference` - uri of actual image in Seaweed (s3) storage container
- `camera_id` - which camera took it
- `camera_snapshot` - state of the camera at the time of capture
- `captured_at` - time of capture
- `file_available` - underlying image resource can be long gone but the record can persist

```sql
-- Metadata for captured images. The physical files live in object storage.
CREATE TABLE images (
  image_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  image_reference TEXT NOT NULL UNIQUE,
  camera_id UUID NOT NULL REFERENCES cameras(camera_id) ON DELETE RESTRICT,
  camera_snapshot JSONB NOT NULL,
  captured_at TIMESTAMPTZ NOT NULL,
  file_available BOOLEAN NOT NULL DEFAULT TRUE
);
```

#### Inference Task

Inference Tasks defines:

- `image_id` - what image
- `camera_subscription_id` - we use this instead of subscription_id because... ❗needs to be clarified 📄
- `model_id` - its added to make queries easier
- `subscription_snapshot` - subscription record at `submitted_at`
- `model_snapshot` - model record at `submitted_at`
- `status` - ❗what statuses did we assign in code 💻
- `created_at` - 😀
- `submitted_at` - when it was submitted to rabbitmq
- `completed_at` - when the inference engine completed the task ❗💻
- `retry_count` - currently unused; should record number of retries
- `image_id` and `camera_subscription_id` uniquely identify a task

```sql
CREATE TABLE inference_tasks (
  task_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  image_id UUID NOT NULL REFERENCES images(image_id) ON DELETE RESTRICT,
  camera_subscription_id UUID NOT NULL REFERENCES camera_subscriptions(camera_subscription_id) ON DELETE RESTRICT,
  model_id UUID NOT NULL REFERENCES models(model_id) ON DELETE RESTRICT,
  subscription_snapshot JSONB NOT NULL,
  model_snapshot JSONB NOT NULL,
  status TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  submitted_at TIMESTAMPTZ,
  completed_at TIMESTAMPTZ,
  retry_count INTEGER NOT NULL DEFAULT 0 CHECK (retry_count >= 0),

  CONSTRAINT uq_task_image_subscription UNIQUE (image_id, camera_subscription_id)
);
```

#### Inference Result

Inference Results defines:

- `task_id` - what task is this the result for
- `status` - ❗💻
- `completed_at` - 😀
- `processing_duration` - go standard ❗
- `detection_count` - 😀
- `result_metadata` - ❗📄🤖💻

```sql
-- Final outcome of an inference task.
CREATE TABLE inference_results (
  result_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  task_id UUID NOT NULL UNIQUE REFERENCES inference_tasks(task_id) ON DELETE RESTRICT,
  status TEXT NOT NULL,
  completed_at TIMESTAMPTZ NOT NULL,
  processing_duration INTERVAL,
  detection_count INTEGER NOT NULL DEFAULT 0 CHECK (detection_count >= 0),
  result_metadata JSONB
);
```

#### Detections

Detections defines:

- `result_id` - what result does this detection belong to
- `class_id` - 🤖
- `class_name` - 😀
- `confidence` - 😀
- `x_min` and `y_min` - 0 to 1 normalized coordinates
- `heigh` and `width` - 0 to 1 normalized height and width

```sql
-- Individual detections produced by an inference result.
CREATE TABLE detections (
  detection_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  result_id UUID NOT NULL REFERENCES inference_results(result_id) ON DELETE RESTRICT,
  class_id INTEGER NOT NULL,
  class_name TEXT NOT NULL,
  confidence NUMERIC(6,5) NOT NULL CHECK (confidence >= 0 AND confidence <= 1),
  x_min NUMERIC(8,7) NOT NULL CHECK (x_min >= 0 AND x_min <= 1),
  y_min NUMERIC(8,7) NOT NULL CHECK (y_min >= 0 AND y_min <= 1),
  width NUMERIC(8,7) NOT NULL CHECK (width > 0 AND width <= 1),
  height NUMERIC(8,7) NOT NULL CHECK (height > 0 AND height <= 1),

  CONSTRAINT chk_detection_bounds CHECK (
    x_min + width <= 1 AND y_min + height <= 1
  )
);
```

#### Indexes

Indexes used to enable easier data retrieval of data

```sql
-- Indexes for common relationship and retrieval queries.
CREATE INDEX idx_subscriptions_model_id
ON subscriptions(model_id);

CREATE INDEX idx_camera_subscriptions_subscription_id
ON camera_subscriptions(subscription_id);

CREATE INDEX idx_images_camera_captured_at
ON images(camera_id, captured_at DESC);

CREATE INDEX idx_tasks_camera_subscription
ON inference_tasks(camera_subscription_id);

CREATE INDEX idx_tasks_model_id
ON inference_tasks(model_id);

CREATE INDEX idx_tasks_status_created_at
ON inference_tasks(status, submitted_at);

CREATE INDEX idx_tasks_camera_subscription_created_at
ON inference_tasks(camera_subscription_id, created_at DESC)
WHERE submitted_at IS NOT NULL;

CREATE INDEX idx_detections_result_id
ON detections(result_id);
```

### Migration History

#### 20261125100900_initial_schema

```sql
-- +goose Up

-- Cameras registered with VISP.
CREATE TABLE cameras (
  camera_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  camera_name TEXT NOT NULL,
  rtsp_url TEXT NOT NULL,
  location TEXT,
  description TEXT,
  status TEXT NOT NULL,
  acquisition_interval INTERVAL NOT NULL CHECK (acquisition_interval > INTERVAL '0 seconds')
);

-- Models managed by VISP.
CREATE TABLE models (
  model_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  model_name TEXT NOT NULL,
  model_reference TEXT NOT NULL,
  model_type TEXT NOT NULL,
  version TEXT NOT NULL,
  status TEXT NOT NULL
);

-- Defines how a model is applied.
CREATE TABLE subscriptions (
  subscription_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  subscription_name TEXT NOT NULL,
  model_id UUID NOT NULL REFERENCES models(model_id) ON DELETE RESTRICT,
  inference_schedule JSONB NOT NULL,
  saving_policy JSONB NOT NULL,
  status TEXT NOT NULL,
  max_image_age INTERVAL
);

-- Assigns subscriptions to cameras.
CREATE TABLE camera_subscriptions (
  camera_subscription_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  camera_id UUID NOT NULL REFERENCES cameras(camera_id) ON DELETE RESTRICT,
  subscription_id UUID NOT NULL REFERENCES subscriptions(subscription_id) ON DELETE RESTRICT,
  status TEXT NOT NULL,

  CONSTRAINT uq_camera_subscription UNIQUE (camera_id, subscription_id)
);

-- Metadata for captured images. The physical files live in object storage.
CREATE TABLE images (
  image_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  image_reference TEXT NOT NULL UNIQUE,
  camera_id UUID NOT NULL REFERENCES cameras(camera_id) ON DELETE RESTRICT,
  camera_snapshot JSONB NOT NULL,
  captured_at TIMESTAMPTZ NOT NULL,
  file_available BOOLEAN NOT NULL DEFAULT TRUE
);

-- Records of inference work submitted for processing.
CREATE TABLE inference_tasks (
  task_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  image_id UUID NOT NULL REFERENCES images(image_id) ON DELETE RESTRICT,
  camera_subscription_id UUID NOT NULL REFERENCES camera_subscriptions(camera_subscription_id) ON DELETE RESTRICT,
  model_id UUID NOT NULL REFERENCES models(model_id) ON DELETE RESTRICT,
  subscription_snapshot JSONB NOT NULL,
  model_snapshot JSONB NOT NULL,
  status TEXT NOT NULL,
  submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  completed_at TIMESTAMPTZ,
  retry_count INTEGER NOT NULL DEFAULT 0 CHECK (retry_count >= 0),

  CONSTRAINT uq_task_image_subscription UNIQUE (image_id, camera_subscription_id)
);

-- Final outcome of an inference task.
CREATE TABLE inference_results (
  result_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  task_id UUID NOT NULL UNIQUE REFERENCES inference_tasks(task_id) ON DELETE RESTRICT,
  status TEXT NOT NULL,
  completed_at TIMESTAMPTZ NOT NULL,
  processing_duration INTERVAL,
  detection_count INTEGER NOT NULL DEFAULT 0 CHECK (detection_count >= 0),
  result_metadata JSONB
);

-- Individual detections produced by an inference result.
CREATE TABLE detections (
  detection_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  result_id UUID NOT NULL REFERENCES inference_results(result_id) ON DELETE RESTRICT,
  class_id INTEGER NOT NULL,
  class_name TEXT NOT NULL,
  confidence NUMERIC(6,5) NOT NULL CHECK (confidence >= 0 AND confidence <= 1),
  x_min NUMERIC(8,7) NOT NULL CHECK (x_min >= 0 AND x_min <= 1),
  y_min NUMERIC(8,7) NOT NULL CHECK (y_min >= 0 AND y_min <= 1),
  width NUMERIC(8,7) NOT NULL CHECK (width > 0 AND width <= 1),
  height NUMERIC(8,7) NOT NULL CHECK (height > 0 AND height <= 1),

  CONSTRAINT chk_detection_bounds CHECK (
    x_min + width <= 1 AND y_min + height <= 1
  )
);

-- Indexes for common relationship and retrieval queries.
CREATE INDEX idx_subscriptions_model_id
ON subscriptions(model_id);

CREATE INDEX idx_camera_subscriptions_subscription_id
ON camera_subscriptions(subscription_id);

CREATE INDEX idx_images_camera_captured_at
ON images(camera_id, captured_at DESC);

CREATE INDEX idx_tasks_camera_subscription
ON inference_tasks(camera_subscription_id);

CREATE INDEX idx_tasks_model_id
ON inference_tasks(model_id);

CREATE INDEX idx_tasks_status_submitted_at
ON inference_tasks(status, submitted_at);

CREATE INDEX idx_detections_result_id
ON detections(result_id);


-- +goose Down

DROP TABLE IF EXISTS detections;
DROP TABLE IF EXISTS inference_results;
DROP TABLE IF EXISTS inference_tasks;
DROP TABLE IF EXISTS images;
DROP TABLE IF EXISTS camera_subscriptions;
DROP TABLE IF EXISTS subscriptions;
DROP TABLE IF EXISTS models;
DROP TABLE IF EXISTS cameras;

```

#### 20261201152500_inference_task_timestamps

```sql
-- +goose Up
ALTER TABLE inference_tasks
RENAME COLUMN submitted_at TO created_at;

ALTER TABLE inference_tasks
ADD COLUMN submitted_at TIMESTAMPTZ;

ALTER INDEX idx_tasks_status_submitted_at
RENAME TO idx_tasks_status_created_at;

CREATE INDEX idx_tasks_camera_subscription_created_at
ON inference_tasks (camera_subscription_id, created_at DESC)
WHERE submitted_at IS NOT NULL;

-- +goose Down
DROP INDEX idx_tasks_camera_subscription_created_at;

ALTER INDEX idx_tasks_status_created_at
RENAME TO idx_tasks_status_submitted_at;

ALTER TABLE inference_tasks
DROP COLUMN submitted_at;

ALTER TABLE inference_tasks
RENAME COLUMN created_at TO submitted_at;

```

## 2. Environment Configuration

### PostgresDB

```dotenv
POSTGRES_HOST=<REDACTED>
POSTGRES_PORT=<REDACTED>
POSTGRES_DB=<REDACTED>
POSTGRES_USER=<REDACTED>
POSTGRES_PASSWORD=<REDACTED>
POSTGRES_SSLMODE=<REDACTED>
```

### RTSP

```dotenv
RTSP_URL=<REDACTED>
```

### S3-compatible object storage

```dotenv
S3_ENDPOINT=<REDACTED>
S3_REGION=<REDACTED>
S3_BUCKET=<REDACTED>
S3_ACCESS_KEY=<REDACTED>
S3_SECRET_KEY=<REDACTED>
```

### Image Retention

```dotenv
IMAGE_RETENTION_PERIOD=<REDACTED>
IMAGE_RETENTION_CHECK_INTERVAL=<REDACTED>
```

### RabbitMQ

```dotenv
VISP_RABBITMQ_URL=<REDACTED>
```

### Inference Engine

```dotenv
TEST_MODEL_ID=<REDACTED>
MODEL_REFERENCE=<REDACTED>
```

## 3. Communication Contracts

### 3.1 HTTP API

#### Acquisition–Server API

- GET /api/cameras
- POST /api/frames
- POST /api/heartbeat
- POST /api/cameras/{camera_id}/status

#### Server API


| Method | Endpoint | Description | Status |
|---|---|---|---|
| GET | `/health` | Health check | Implemented |
| GET | `/api/cameras` | List registered cameras | Implemented |
| POST | `/api/frames` | Receive camera frames | Implemented |
| POST | `/api/heartbeat` | Receive acquisition heartbeat | Implemented |
| POST | `/api/cameras/{camera_id}/status` | Update camera connection status | Implemented |
| GET | `/api/images/{image_id}` | Retrieve an image | Implemented |
| GET | `/api/detections` | Query detections by camera, time range, object class, and confidence | ❗ Pending – Milestone 8 |
| POST | `/api/images` | Retrieve image metadata for multiple image IDs | ❗ Pending – Milestone 8 |


### 3.2 RabbitMQ Messaging

RabbitMQ provides asynchronous communication between the VISP Server and Inference Engine.

The Server publishes inference jobs. The Inference Engine consumes jobs, retrieves the referenced image from SeaweedFS, executes inference, and publishes results.

#### Inference Jobs

Jobs contain:
- `task_id` - inference task identifier
- `model_id` - model identifier, used for routing
- `image_reference` - image location in File Storage

The Engine validates that all three fields are non-empty strings and that the AMQP `CorrelationId` matches `task_id`.

Jobs are consumed from model-specific queues.

#### Inference Results

Results contain:
- `task_id` - original inference task identifier
- `status` - inference outcome ❗ The result dataclass accepts a string, but the supplied Engine implementation only shows creation of `completed` results.
- `completed_at` - inference completion timestamp, serialized as UTC ISO 8601
- `processing_duration` - processing time in nanoseconds
- `detections` - detected objects, including class information, confidence, and normalized bounding-box coordinates

A result may include a `failure_reason` AMQP header. ❗ The publisher supports this header, but the application callback does not currently publish failed results or supply a failure reason.

#### RabbitMQ Topology

- Jobs exchange: `visp.inference.jobs` (direct, durable)
- Job queues: `visp.inference.jobs.<model_id>` (durable)
- Job routing key: `model_id`
- Results exchange: `visp.inference.results` (direct, durable)
- Results routing key: `inference.result`
- Results queue: `visp.inference.results` ❗ Declared and bound by the Server-side implementation; not by the supplied Engine messaging package.

#### Message Properties

- Content type: `application/json`
- Delivery mode: persistent
- Correlation ID: matches `task_id`

The Engine enables publisher confirmations for result messages.

#### Message Handling

- The Engine decodes and validates each incoming job.
- It retrieves the image from SeaweedFS and passes the image bytes to the inference engine.
- It publishes the inference result before acknowledging the job.
- If job decoding, image retrieval, inference, or result publishing fails, the application rejects the job without requeueing it.
- Successful result publication is followed by acknowledgement of the consumed job.

❗ The current application does not publish a `failed` inference result when job processing fails. It rejects the original job instead. This differs from the messaging contract's failed-result flow.

## 4. Storage

## 5. Inference Engine

Python application responsible for executing computer vision inference jobs.

- **Application:** `InferenceApplication` coordinates RabbitMQ messaging, S3 storage, and the inference engine.
- **Job consumption:** Consumes jobs from the model-specific queue `visp.inference.jobs.<model_id>`.
- **Job validation:** Validates the JSON payload fields (`task_id`, `model_id`, `image_reference`) and checks that the AMQP `CorrelationId` matches `task_id`.
- **Image retrieval:** Retrieves image bytes directly from SeaweedFS using the S3 API and the supplied `image_reference`.
- **Image decoding:** Opens image bytes using Pillow.
- **Model loading:** Loads the configured model during `InferenceEngine` initialization using `model_reference`.
- **Inference:** Executes object detection using Ultralytics YOLO.
- **Detection output:** Returns `class_id`, `class_name`, `confidence`, `x_min`, `y_min`, `width`, and `height`. Bounding-box coordinates are normalized relative to the original image dimensions.
- **Result publishing:** Publishes results to `visp.inference.results` using routing key `inference.result`. The result includes `task_id`, status, completion timestamp, processing duration in nanoseconds, and detections.
- **Acknowledgement:** Acknowledges the consumed job after successful result publication. Processing or publishing errors result in rejection without requeueing.
- **Database access:** None. The Engine does not communicate with PostgreSQL or the Server API.
- **Storage access:** Read-only access to SeaweedFS.

❗ The current implementation produces `completed` results. Although the result publisher supports a `failure_reason` header, the application does not currently publish `failed` results. Processing failures reject the original job without requeueing.

❗ The configured `model_id` determines the queue consumed by the Engine. The decoded job's `model_id` is checked for presence but is not explicitly compared against the configured model ID.

```mermaid
flowchart TB
    subgraph IE["Inference Engine Application"]
        direction TB

        APP["InferenceApplication"]

        subgraph COMPONENTS["Internal Components"]
            direction LR
            RMQ["RabbitMQClient"]
            S3["S3Storage"]
            ENGINE["InferenceEngine"]

            ENGINE --> MODEL["Model"]
        end

        APP --> RMQ
        APP --> S3
        APP --> ENGINE
    end

    RMQ <-->|Consume jobs / Publish results| BROKER[("RabbitMQ")]
    S3 -->|Retrieve image| STORAGE[("SeaweedFS")]
```

```mermaid
classDiagram
    class InferenceApplication {
        -RabbitMQClient messaging
        -S3Storage storage
        -InferenceEngine engine
        +run()
        +close()
        -_on_job()
    }

    class RabbitMQClient {
        +consume()
        +publish()
        +ack()
        +nack()
        +close()
    }

    class S3Storage {
        +get_image()
    }

    class InferenceEngine {
        -Model model
        +detect()
    }

    class Model {
        -model_id
        -YOLO model
        +detect()
    }

    InferenceApplication *-- RabbitMQClient
    InferenceApplication *-- S3Storage
    InferenceApplication *-- InferenceEngine
    InferenceEngine *-- Model
```
### Configuration

- `VISP_RABBITMQ_URL` – RabbitMQ connection URL.
- `TEST_MODEL_ID` – Model identifier used for queue selection and model configuration.
- `S3_ENDPOINT` – S3-compatible storage endpoint.
- `S3_REGION` – S3 region.
- `S3_BUCKET` – Storage bucket.
- `S3_ACCESS_KEY` / `S3_SECRET_KEY` – Storage credentials.
- `MODEL_REFERENCE` – Model artifact reference.

❗ `TEST_MODEL_ID` is the environment variable currently used by the implementation.

## 5. Test Infrastructure
