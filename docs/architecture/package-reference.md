# Entry points
## Camere Acquisition
cmd/camera-acquisition/main.go
## Visp Server
cmd/visp-server/main.go
## Inference Engine
inference-engine/inference_engine/main.py
__init__.py
# Inference Engine Component
inference-engine/inference_engine
## Config
config.py
## Engine
engine.py
## Messaging
messaging.py
jobs.py
results.py
## Inference Engine Tests
test_config.py
test_engine.py
test_jobs_integration.py
test_jobs.py
test_messaging_integration.py
test_results_integration.py
test_results.py
# Acquisition Package
├── internal
│   ├── acquisition
│   │   ├── acquisition.go
│   │   ├── acquisition_test.go
│   │   ├── camera.go
│   │   ├── camera_test.go
│   │   ├── client.go
│   │   ├── client_test.go
│   │   ├── h265_decoder.go
│   │   ├── h265_decoder_test.go
│   │   ├── stream.go
│   │   ├── stream_test.go
# Config
│   ├── config
│   │   ├── config.go
│   │   └── config_test.go
# Database
│   │   ├── camera_subscription.go
│   │   ├── camera_subscription_test.go
│   │   ├── database.go
│   │   ├── database_test.go
│   │   ├── inference_result.go
│   │   ├── inference_result_test.go
│   │   ├── inference_task.go
│   │   ├── inference_task_test.go
│   │   ├── integration_test_helpers_test.go
│   │   └── latest_image_test.go
## Database Migrations
├── migrations
│   ├── 20261125100900_initial_schema.sql
│   └── 20261201152500_inference_task_timestamps.sql
# Messaging
inference_job.go
inference_job_publisher.go
inference_job_publisher_test.go
inference_job_test.go
inference_result_consumer.go
inference_result_consumer_test.go
inference_result.go
inference_result_test.go
rabbitmq.go
rabbitmq_test.go
# Server
cameras.go
frames.go
frames_test.go
inference_dispatch.go
inference_dispatch_integration_test.go
inference_dispatch_test.go
inference_results.go
inference_results_integration_test.go
inference_results_test.go
inference_scheduler.go
inference_scheduler_integration_test.go
inference_scheduler_test.go
middleware.go
middleware_test.go
retention.go
retention_test.go
server.go
server_test.go
# Storage
s3.go
s3_test.go
