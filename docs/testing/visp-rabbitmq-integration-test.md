# VISP RabbitMQ Integration and Messaging Tests

**Purpose:** Document the testing performed for Milestone 6A (RabbitMQ Configuration and Connectivity) and Milestone 6B (Messaging Contracts and Topology).

This document records how to verify that VISP can connect to RabbitMQ, publish inference jobs using the agreed messaging contract, and consume inference results using the corresponding result contract.

It complements the general Go test suite (`go test ./...`) by documenting the additional integration tests that require a running RabbitMQ broker.

The document should be updated as further inference workflow testing is completed in Milestone 6.

## 1. Scope

The testing documented here covers:

- RabbitMQ configuration and environment-variable validation.
- RabbitMQ broker availability and connectivity.
- Server connection to RabbitMQ.
- Inference job serialization and publishing.
- Model-specific job routing.
- Inference result serialization and consumption.
- Task correlation through AMQP message properties.
- Message acknowledgement, rejection, and redelivery.

The tests do not yet verify the complete inference workflow. In particular, they do not test Server-managed scheduling, inference task persistence, execution by the Inference Engine, or persistence of inference results in PostgreSQL. Those are addressed by subsequent Milestone 6 work.

## 2. RabbitMQ architecture under test

The initial messaging topology uses two durable direct exchanges.

| Component | Name | Type / purpose |
|---|---|---|
| Job exchange | `visp.inference.jobs` | Direct exchange for inference jobs |
| Job queues | Model-specific | One queue per supported model |
| Job routing key | `model_id` | Routes jobs to the appropriate model queue |
| Result exchange | `visp.inference.results` | Direct exchange for inference results |
| Result queue | `visp.inference.results` | Shared queue consumed by the Server |
| Result routing key | `inference.result` | Routes inference results to the shared queue |

The job publisher uses the model ID as its routing key. The Inference Engine consumes only the queue for a model it supports.

The Inference Engine publishes results to the shared result exchange. The Server consumes those results and correlates them with existing tasks using `task_id`.

The application-level `task_id` is also placed in the AMQP `CorrelationId` property for both job and result messages.

The JSON payload remains the authoritative application-level contract. RabbitMQ properties provide transport-level information.

## 3. Prerequisites

Have the following available:

- RabbitMQ installed and running.
- The VISP PostgreSQL database accessible.
- SeaweedFS running and accessible.
- The VISP database schema migrated.
- The VISP `.env` file configured with the required Server settings.
- Go dependencies downloaded.

The RabbitMQ integration tests use `config.LoadServer()`. Consequently, the required Server configuration must be available through environment variables, including the database, object-storage, and RabbitMQ settings.

Do not paste or commit database passwords, S3 credentials, or RabbitMQ credentials into test notes or source control.

## 4. Start and verify RabbitMQ

### Start RabbitMQ

On the current Arch/Omarchy development environment, RabbitMQ is managed through systemd.

Start the service:

```bash
sudo systemctl enable --now rabbitmq.service
```

Check its status:

```bash
sudo systemctl status rabbitmq.service
```

Verify that the broker is responding:

```bash
sudo rabbitmqctl status
```

The broker should report its running status and an AMQP listener, normally on port `5672`.

### Verify connections

RabbitMQ connections can be inspected using:

```bash
sudo rabbitmqctl list_connections name user state channels
```

When the VISP Server is running, its connection should appear in the output.

After stopping the Server, its connection should disappear.

This was used to verify that the Server establishes a RabbitMQ connection during startup and closes it during shutdown.

### Project Makefile commands

The project includes convenience targets for managing and checking RabbitMQ:

```bash
make run-rabbitmq
make check-rabbitmq
make stop-rabbitmq
```

Use the Makefile definitions as the authoritative reference for the exact commands executed by each target.

## 5. Verify Server connectivity

The
