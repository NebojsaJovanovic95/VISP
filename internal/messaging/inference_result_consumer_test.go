package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

const testInferenceResultRoutingKey = "test"

func TestInferenceResultConsumerIntegration(t *testing.T) {
	if os.Getenv("VISP_RABBITMQ_INTEGRATION_TEST") != "1" {
		t.Skip("set VISP_RABBITMQ_INTEGRATION_TEST=1 to run RabbitMQ integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load server config: %v", err)
	}

	rabbitMQ, err := NewRabbitMQ(cfg.RabbitMQ.URL)
	if err != nil {
		t.Fatalf("connect to RabbitMQ: %v", err)
	}
	defer rabbitMQ.Close()

	queueName := fmt.Sprintf("visp.inference.results.test.%s", uuid.NewString())
	defer func() {
		cleanupChannel, err := rabbitMQ.connection.Channel()
		if err != nil {
			t.Errorf("open queue cleanup channel: %v", err)
			return
		}
		defer cleanupChannel.Close()

		_, err = cleanupChannel.QueueDelete(queueName, false, false, false)
		if err != nil {
			t.Errorf("delete test queue: %v", err)
		}
	}()

	consumer, err := newInferenceResultConsumer(rabbitMQ, queueName, testInferenceResultRoutingKey)
	if err != nil {
		t.Fatalf("initialize inference result consumer: %v", err)
	}
	defer func() {
		if err := consumer.Close(); err != nil {
			t.Errorf("close inference result consumer: %v", err)
		}
	}()

	results, err := consumer.Consume(ctx)
	if err != nil {
		t.Fatalf("start inference result consumer: %v", err)
	}

	publisherChannel, err := rabbitMQ.connection.Channel()
	if err != nil {
		t.Fatalf("open publisher channel: %v", err)
	}
	defer publisherChannel.Close()

	publish := func(body []byte, taskID string) {
		t.Helper()

		err := publisherChannel.PublishWithContext(
			ctx,
			inferenceResultExchange,
			testInferenceResultRoutingKey,
			false,
			false,
			amqp.Publishing{
				ContentType:   "application/json",
				DeliveryMode:  amqp.Persistent,
				CorrelationId: taskID,
				Body:          body,
			},
		)
		if err != nil {
			t.Fatalf("publish inference result: %v", err)
		}
	}

	// Publish a valid inference result.
	expected := InferenceResult{
		TaskID:             "task-" + uuid.NewString(),
		Status:             "completed",
		CompletedAt:        time.Now().UTC().Truncate(time.Second),
		ProcessingDuration: 420 * time.Millisecond,
		Detections:         []Detection{},
	}

	validBody, err := json.Marshal(expected)
	if err != nil {
		t.Fatalf("marshal inference result: %v", err)
	}

	publish(validBody, expected.TaskID)

	// Verify the valid result.
	select {
	case got := <-results:
		if got.Err != nil {
			t.Fatalf("unexpected decoding error: %v", got.Err)
		}
		if got.Result.TaskID != expected.TaskID {
			t.Errorf("unexpected task ID: got %s, want %s", got.Result.TaskID, expected.TaskID)
		}
		if got.Result.Status != expected.Status {
			t.Errorf("unexpected status: got %s, want %s", got.Result.Status, expected.Status)
		}
		if !got.Result.CompletedAt.Equal(expected.CompletedAt) {
			t.Errorf("unexpected completed_at: got %v, want %v", got.Result.CompletedAt, expected.CompletedAt)
		}
		if got.Result.ProcessingDuration != expected.ProcessingDuration {
			t.Errorf("unexpected processing duration: got %s, want %s", got.Result.ProcessingDuration, expected.ProcessingDuration)
		}
		if got.delivery.DeliveryTag == 0 {
			t.Error("expected original RabbitMQ delivery to be retained")
		}

		// Reject the message and requeue it.
		if err := got.Reject(true); err != nil {
			t.Fatalf("reject inference result with requeue: %v", err)
		}

	case <-ctx.Done():
		t.Fatal("timed out waiting for valid inference result")
	}

	// Verify RabbitMQ redelivers the valid result.
	select {
	case redelivered := <-results:
		if redelivered.Err != nil {
			t.Fatalf("unexpected decoding error on redelivery: %v", redelivered.Err)
		}
		if redelivered.Result.TaskID != expected.TaskID {
			t.Errorf(
				"unexpected redelivered task ID: got %s, want %s",
				redelivered.Result.TaskID,
				expected.TaskID,
			)
		}
		if !redelivered.delivery.Redelivered {
			t.Error("expected message to be marked as redelivered")
		}

		// Acknowledge the redelivered message.
		if err := redelivered.Ack(); err != nil {
			t.Fatalf("acknowledge inference result: %v", err)
		}

	case <-ctx.Done():
		t.Fatal("timed out waiting for redelivered inference result")
	}

	// Publish a malformed inference result.
	publish([]byte("{invalid json"), "malformed-"+uuid.NewString())

	// Verify the malformed result is forwarded with a decoding error.
	select {
	case got := <-results:
		if got.Err == nil {
			t.Fatal("expected decoding error for malformed message")
		}
		if got.delivery.DeliveryTag == 0 {
			t.Error("expected original RabbitMQ delivery to be retained")
		}

		// Reject the malformed message without requeueing it.
		if err := got.Reject(false); err != nil {
			t.Fatalf("reject malformed inference result: %v", err)
		}

	case <-ctx.Done():
		t.Fatal("timed out waiting for malformed inference result")
	}
}
