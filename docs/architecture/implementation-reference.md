# Implementation Reference

This document outlines how architecture is actually implemented.

### Legend
- 😀 - self explanatory
- ❗ - unclear
- 📄 - consult architecture
- 🤖 - consult the AI
- 💻 - consult code implemented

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
ON inference_tasks(status, created_at);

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
