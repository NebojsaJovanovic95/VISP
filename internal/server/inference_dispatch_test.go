package server

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/NebojsaJovanovic95/VISP/internal/database"
	"github.com/NebojsaJovanovic95/VISP/internal/messaging"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

func TestDispatchInferenceTasks(t *testing.T) {
	if os.Getenv("VISP_RABBITMQ_INTEGRATION_TEST") != "1" {
		t.Skip("RabbitMQ integration test is not enabled")
	}

	server, pool := newSchedulerIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	prefix := "dispatch-integration-" + uuid.NewString() + "-"
	registerSchedulerIntegrationCleanup(t, pool, prefix)

	cameraID := createSchedulerTestCamera(t, ctx, pool, prefix+"camera")
	modelID := createSchedulerTestModel(t, ctx, pool, prefix+"model")

	// Create two assignments that share the same model and image.
	firstAssignment := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "first", "",
	)
	secondAssignment := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "second", "",
	)

	imageID := createSchedulerTestImage(
		t,
		ctx,
		pool,
		cameraID,
		time.Now().UTC(),
	)

	now := time.Now().UTC().Add(-time.Minute)

	firstTaskID := createSchedulerTestTask(
		t, ctx, pool, firstAssignment, imageID, now,
	)
	secondTaskID := createSchedulerTestTask(
		t, ctx, pool, secondAssignment, imageID, now,
	)

	// Initialize a publisher and declare the test model's queue.
	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}

	rabbitMQ, err := messaging.NewRabbitMQ(cfg.RabbitMQ.URL)
	if err != nil {
		t.Fatalf("connect to RabbitMQ: %v", err)
	}
	defer rabbitMQ.Close()

	publisher, err := messaging.NewInferenceJobPublisher(rabbitMQ)
	if err != nil {
		t.Fatalf("initialize inference job publisher: %v", err)
	}
	defer publisher.Close()

	if err := publisher.DeclareModelQueue(modelID); err != nil {
		t.Fatalf("declare model queue: %v", err)
	}

	server.inferenceJobPublisher = publisher

	// Open a separate connection to consume and verify published jobs.
	verificationConnection, err := amqp.Dial(cfg.RabbitMQ.URL)
	if err != nil {
		t.Fatalf("connect verification client to RabbitMQ: %v", err)
	}
	defer verificationConnection.Close()

	channel, err := verificationConnection.Channel()
	if err != nil {
		t.Fatalf("open verification channel: %v", err)
	}
	defer channel.Close()

	queueName := "visp.inference.jobs." + modelID
	consumerTag := "dispatch-test-" + uuid.NewString()

	deliveries, err := channel.ConsumeWithContext(
		ctx,
		queueName,
		consumerTag,
		true,  // auto-acknowledge
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,
	)
	if err != nil {
		t.Fatalf("register test consumer: %v", err)
	}

	// Remove the test queue after consumption.
	defer func() {
		if err := channel.Cancel(consumerTag, false); err != nil {
			t.Errorf("cancel test consumer: %v", err)
		}

		if _, err := channel.QueueDelete(
			queueName,
			false,
			false,
			false,
		); err != nil {
			t.Errorf("delete test queue: %v", err)
		}
	}()

	tasks := []database.InferenceTask{
		{
			TaskID:  firstTaskID,
			ImageID: imageID,
			ModelID: modelID,
		},
		{
			TaskID:  secondTaskID,
			ImageID: imageID,
			ModelID: modelID,
		},
	}

	if err := server.dispatchInferenceTasks(ctx, tasks); err != nil {
		t.Fatalf("dispatch inference tasks: %v", err)
	}

	expectedJobs := map[string]messaging.InferenceJob{
		firstTaskID: {
			TaskID:         firstTaskID,
			ModelID:        modelID,
			ImageReference: "frames/" + imageID + ".png",
		},
		secondTaskID: {
			TaskID:         secondTaskID,
			ModelID:        modelID,
			ImageReference: "frames/" + imageID + ".png",
		},
	}

	// Verify that RabbitMQ received both expected jobs.
	for range len(expectedJobs) {
		select {
		case delivery, ok := <-deliveries:
			if !ok {
				t.Fatal("delivery channel closed unexpectedly")
			}

			var got messaging.InferenceJob
			if err := json.Unmarshal(delivery.Body, &got); err != nil {
				t.Fatalf("decode inference job: %v", err)
			}

			want, exists := expectedJobs[got.TaskID]
			if !exists {
				t.Errorf("received unexpected inference job: %+v", got)
				continue
			}

			if got != want {
				t.Errorf("unexpected job payload: got %+v, want %+v", got, want)
			}

			if delivery.RoutingKey != modelID {
				t.Errorf(
					"expected routing key %q, got %q",
					modelID,
					delivery.RoutingKey,
				)
			}

			if delivery.CorrelationId != got.TaskID {
				t.Errorf(
					"expected correlation ID %q, got %q",
					got.TaskID,
					delivery.CorrelationId,
				)
			}

			delete(expectedJobs, got.TaskID)

		case <-ctx.Done():
			t.Fatalf("timed out waiting for inference jobs: %v", ctx.Err())
		}
	}

	if len(expectedJobs) != 0 {
		t.Errorf("expected jobs were not received: %v", expectedJobs)
	}

	// Verify that both tasks were marked as submitted in PostgreSQL.
	for _, taskID := range []string{firstTaskID, secondTaskID} {
		task, err := server.db.GetInferenceTask(ctx, taskID)
		if err != nil {
			t.Fatalf("get inference task %s: %v", taskID, err)
		}

		if task.Status != database.InferenceTaskStatusSubmitted {
			t.Errorf(
				"expected task %s status %q, got %q",
				taskID,
				database.InferenceTaskStatusSubmitted,
				task.Status,
			)
		}

		if task.SubmittedAt == nil {
			t.Errorf("expected submitted_at for task %s", taskID)
		}
	}
}

func TestDispatchInferenceTasksNoTasks(t *testing.T) {
	server := &Server{}

	if err := server.dispatchInferenceTasks(
		context.Background(),
		nil,
	); err != nil {
		t.Fatalf("dispatch empty task list: %v", err)
	}
}

func TestDispatchInferenceTasksPublisherUnavailable(t *testing.T) {
	server, pool := newSchedulerIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	prefix := "dispatch-unavailable-" + uuid.NewString() + "-"
	registerSchedulerIntegrationCleanup(t, pool, prefix)

	cameraID := createSchedulerTestCamera(t, ctx, pool, prefix+"camera")
	modelID := createSchedulerTestModel(t, ctx, pool, prefix+"model")

	assignment := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "assignment", "",
	)

	imageID := createSchedulerTestImage(
		t, ctx, pool, cameraID, time.Now().UTC(),
	)

	taskID := createSchedulerTestTask(
		t, ctx, pool, assignment, imageID, time.Now().UTC(),
	)

	// An unavailable publisher simulates a publication failure.
	server.inferenceJobPublisher = &messaging.InferenceJobPublisher{}

	err := server.dispatchInferenceTasks(ctx, []database.InferenceTask{
		{
			TaskID:  taskID,
			ImageID: imageID,
			ModelID: modelID,
		},
	})
	if err == nil {
		t.Fatal("expected an error when publisher is unavailable")
	}

	assertInferenceTaskPending(t, ctx, server.db, taskID)
}

func TestDispatchInferenceTasksImageUnavailable(t *testing.T) {
	server, pool := newSchedulerIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	prefix := "dispatch-image-unavailable-" + uuid.NewString() + "-"
	registerSchedulerIntegrationCleanup(t, pool, prefix)

	cameraID := createSchedulerTestCamera(t, ctx, pool, prefix+"camera")
	modelID := createSchedulerTestModel(t, ctx, pool, prefix+"model")

	assignment := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "assignment", "",
	)

	imageID := createSchedulerTestImage(
		t, ctx, pool, cameraID, time.Now().UTC(),
	)

	taskID := createSchedulerTestTask(
		t, ctx, pool, assignment, imageID, time.Now().UTC(),
	)

	// Mark the image unavailable before attempting dispatch.
	if _, err := pool.Exec(ctx, `
		UPDATE images
		SET file_available = FALSE
		WHERE image_id = $1
	`, imageID); err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	// Publisher is present, but dispatch must reject the unavailable image
	// before attempting publication.
	server.inferenceJobPublisher = &messaging.InferenceJobPublisher{}

	err := server.dispatchInferenceTasks(ctx, []database.InferenceTask{
		{
			TaskID:  taskID,
			ImageID: imageID,
			ModelID: modelID,
		},
	})
	if err == nil {
		t.Fatal("expected an error for unavailable image")
	}

	assertInferenceTaskPending(t, ctx, server.db, taskID)
}

func assertInferenceTaskPending(
	t *testing.T,
	ctx context.Context,
	db *database.Database,
	taskID string,
) {
	t.Helper()

	task, err := db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get inference task: %v", err)
	}

	if task.Status != database.InferenceTaskStatusPending {
		t.Errorf(
			"expected task status %q, got %q",
			database.InferenceTaskStatusPending,
			task.Status,
		)
	}

	if task.SubmittedAt != nil {
		t.Errorf("expected nil submitted_at, got %v", *task.SubmittedAt)
	}
}
