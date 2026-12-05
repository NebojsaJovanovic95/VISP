package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/NebojsaJovanovic95/VISP/internal/database"
	"github.com/NebojsaJovanovic95/VISP/internal/messaging"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

func TestInferenceResultConsumerIntegration(t *testing.T) {
	if os.Getenv("VISP_RABBITMQ_INTEGRATION_TEST") != "1" {
		t.Skip("set VISP_RABBITMQ_INTEGRATION_TEST=1 to run RabbitMQ integration tests")
	}

	server, pool, ctx, taskID := newInferenceResultPersistenceFixture(t)
	_, _, _, sentinelTaskID := newInferenceResultPersistenceFixture(t)
	_, _, _, failedTaskID := newInferenceResultPersistenceFixture(t)

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}

	rabbitMQ, err := messaging.NewRabbitMQ(cfg.RabbitMQ.URL)
	if err != nil {
		t.Fatalf("connect to RabbitMQ: %v", err)
	}
	t.Cleanup(func() {
		rabbitMQ.Close()
	})

	server.rabbitMQ = rabbitMQ

	queueName := fmt.Sprintf("visp.inference.results.test.%s", uuid.NewString())
	testRoutingKey := "test"

	t.Cleanup(func() {
		if err := messaging.DeleteQueue(rabbitMQ, queueName); err != nil {
			t.Errorf("delete test results queue: %v", err)
		}
	})

	server.inferenceResultConsumer, err = messaging.NewInferenceResultConsumerWithQueue(
		rabbitMQ,
		queueName,
		testRoutingKey,
	)
	if err != nil {
		t.Fatalf("initialize test inference result consumer: %v", err)
	}

	consumerCtx, cancelConsumer := context.WithCancel(ctx)

	consumerDone := make(chan struct{})
	consumerErr := make(chan error, 1)

	go func() {
		defer close(consumerDone)
		consumerErr <- server.runInferenceResultConsumer(consumerCtx)
	}()

	t.Cleanup(func() {
		cancelConsumer()

		select {
		case <-consumerDone:
		case <-time.After(2 * time.Second):
			t.Error("inference result consumer did not stop")
		}

		if err := server.inferenceResultConsumer.Close(); err != nil {
			t.Errorf("close inference result consumer: %v", err)
		}
	})

	publisherConnection, err := amqp.Dial(cfg.RabbitMQ.URL)
	if err != nil {
		t.Fatalf("connect publisher to RabbitMQ: %v", err)
	}
	defer publisherConnection.Close()

	publisherChannel, err := publisherConnection.Channel()
	if err != nil {
		t.Fatalf("open publisher channel: %v", err)
	}
	defer publisherChannel.Close()

	result := messaging.InferenceResult{
		TaskID:             taskID,
		Status:             database.InferenceTaskStatusCompleted,
		CompletedAt:        time.Now().UTC(),
		ProcessingDuration: 250 * time.Millisecond,
		Detections: []messaging.Detection{
			{
				ClassID:    1,
				ClassName:  "person",
				Confidence: 0.95,
				XMin:       0.1,
				YMin:       0.2,
				Width:      0.3,
				Height:     0.4,
			},
		},
	}

	publishResult := func(id string) {
		message := result
		message.TaskID = id

		body, err := json.Marshal(message)
		if err != nil {
			t.Fatalf("marshal inference result: %v", err)
		}

		err = publisherChannel.PublishWithContext(
			ctx,
			"visp.inference.results",
			"inference.result",
			false,
			false,
			amqp.Publishing{
				ContentType:   "application/json",
				DeliveryMode:  amqp.Persistent,
				CorrelationId: id,
				Body:          body,
			},
		)
		if err != nil {
			t.Fatalf("publish inference result for task %s: %v", id, err)
		}
	}

	publishFailure := func(id, reason string) {
		message := messaging.InferenceResult{
			TaskID: id,
			Status: database.InferenceTaskStatusFailed,
		}

		body, err := json.Marshal(message)
		if err != nil {
			t.Fatalf("marshal failed inference result: %v", err)
		}

		err = publisherChannel.PublishWithContext(
			ctx,
			"visp.inference.results",
			"inference.result",
			false,
			false,
			amqp.Publishing{
				ContentType:   "application/json",
				DeliveryMode:  amqp.Persistent,
				CorrelationId: id,
				Headers: amqp.Table{
					"failure_reason": reason,
				},
				Body: body,
			},
		)
		if err != nil {
			t.Fatalf("publish failed inference result: %v", err)
		}
	}

	publishResult(taskID)
	publishResult(taskID) // Duplicate delivery
	publishFailure(failedTaskID, "model execution failed")
	publishResult(sentinelTaskID)

	waitCtx, cancelWait := context.WithTimeout(ctx, 5*time.Second)
	defer cancelWait()

	for {
		var status string
		var detectionCount int

		err := pool.QueryRow(waitCtx, `
			SELECT ir.status, ir.detection_count
			FROM inference_results ir
			WHERE ir.task_id = $1
		`, sentinelTaskID).Scan(&status, &detectionCount)

		if err == nil {
			if status != database.InferenceTaskStatusCompleted {
				t.Fatalf("expected result status completed, got %q", status)
			}
			if detectionCount != 1 {
				t.Fatalf("expected 1 detection, got %d", detectionCount)
			}
			break
		}

		if waitCtx.Err() != nil {
			t.Fatalf("timed out waiting for inference result persistence: %v", waitCtx.Err())
		}

		select {
		case err := <-consumerErr:
			t.Fatalf("inference result consumer stopped unexpectedly: %v", err)
		case <-time.After(25 * time.Millisecond):
		}
	}

	var sentinelTaskStatus string
	err = pool.QueryRow(waitCtx, ` SELECT status FROM inference_tasks WHERE task_id = $1 `, sentinelTaskID).Scan(&sentinelTaskStatus)
	if err != nil {
		t.Fatalf("query sentinel inference task status: %v", err)
	}

	if sentinelTaskStatus != database.InferenceTaskStatusCompleted {
		t.Fatalf("expected sentinel task status completed, got %q", sentinelTaskStatus)
	}

	var failedTaskStatus string
	err = pool.QueryRow(waitCtx, `
    SELECT status
    FROM inference_tasks
    WHERE task_id = $1
		`, failedTaskID).Scan(&failedTaskStatus)
	if err != nil {
		t.Fatalf("query failed inference task status: %v", err)
	}

	if failedTaskStatus != database.InferenceTaskStatusFailed {
		t.Fatalf("expected task status failed, got %q", failedTaskStatus)
	}

	var resultCount int
	err = pool.QueryRow(waitCtx, ` SELECT COUNT(*) FROM inference_results WHERE task_id = $1 `, taskID).Scan(&resultCount)
	if err != nil {
		t.Fatalf("count inference results: %v", err)
	}

	if resultCount != 1 {
		t.Fatalf("expected exactly 1 inference result, got %d", resultCount)
	}

	var detectionCount int
	err = pool.QueryRow(waitCtx, ` SELECT detection_count FROM inference_results WHERE task_id = $1 `, taskID).Scan(&detectionCount)
	if err != nil {
		t.Fatalf("query inference result detection count: %v", err)
	}

	if detectionCount != 1 {
		t.Fatalf("expected 1 detection, got %d", detectionCount)
	}

	var taskStatus string
	err = pool.QueryRow(waitCtx, `
		SELECT status
		FROM inference_tasks
		WHERE task_id = $1
		`, taskID).Scan(&taskStatus)
	if err != nil {
		t.Fatalf("query inference task status: %v", err)
	}

	if taskStatus != database.InferenceTaskStatusCompleted {
		t.Fatalf("expected task status completed, got %q", taskStatus)
	}
}
