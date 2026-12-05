package messaging

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/google/uuid"
)

func TestNewInferenceJobPublisherWithoutRabbitMQ(t *testing.T) {
	publisher, err := NewInferenceJobPublisher(nil)

	if err == nil {
		t.Fatal("expected error when RabbitMQ connection is nil")
	}

	if publisher != nil {
		t.Fatal("expected nil publisher")
	}
}

func TestInferenceJobPublisherCloseNil(t *testing.T) {
	var publisher *InferenceJobPublisher

	if err := publisher.Close(); err != nil {
		t.Errorf("expected nil error when closing nil publisher, got %v", err)
	}
}

func TestInferenceJobPublisherIntegration(t *testing.T) {
	if os.Getenv("VISP_RABBITMQ_INTEGRATION_TEST") != "1" {
		t.Skip("RabbitMQ integration test is not enabled")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}

	rabbitMQ, err := NewRabbitMQ(cfg.RabbitMQ.URL)
	if err != nil {
		t.Fatalf("connect to RabbitMQ: %v", err)
	}
	defer rabbitMQ.Close()

	publisher, err := NewInferenceJobPublisher(rabbitMQ)
	if err != nil {
		t.Fatalf("initialize inference job publisher: %v", err)
	}
	defer publisher.Close()

	channel, err := rabbitMQ.connection.Channel()
	if err != nil {
		t.Fatalf("open test channel: %v", err)
	}
	defer channel.Close()

	modelID := uuid.NewString()
	taskID := uuid.NewString()

	queueName := inferenceJobQueueName(modelID)

	// Remove the durable test queue after the integration test.
	defer func() {
		cleanupChannel, err := rabbitMQ.connection.Channel()
		if err != nil {
			t.Errorf("open queue cleanup channel: %v", err)
			return
		}
		defer cleanupChannel.Close()

		_, err = cleanupChannel.QueueDelete(
			queueName,
			false, // if-unused
			false, // if-empty
			false, // no-wait
		)
		if err != nil {
			t.Errorf("delete test queue: %v", err)
		}
	}()

	// The publisher owns model-specific queue declaration and binding.
	if err := publisher.DeclareModelQueue(modelID); err != nil {
		t.Fatalf("declare model queue: %v", err)
	}

	// Verify that declaring an existing queue and binding is idempotent.
	if err := publisher.DeclareModelQueue(modelID); err != nil {
		t.Fatalf("declare model queue a second time: %v", err)
	}

	deliveries, err := channel.ConsumeWithContext(
		ctx,
		queueName,
		"",
		true,  // auto-acknowledge
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,
	)
	if err != nil {
		t.Fatalf("register test consumer: %v", err)
	}

	job := InferenceJob{
		TaskID:         taskID,
		ModelID:        modelID,
		ImageReference: "frames/integration-test.png",
	}

	// Publish returns only after RabbitMQ acknowledges the message.
	if err := publisher.Publish(ctx, job); err != nil {
		t.Fatalf("publish inference job: %v", err)
	}

	select {
	case delivery, ok := <-deliveries:
		if !ok {
			t.Fatal("delivery channel closed unexpectedly")
		}

		var got InferenceJob
		if err := json.Unmarshal(delivery.Body, &got); err != nil {
			t.Fatalf("decode inference job: %v", err)
		}

		if got != job {
			t.Errorf("unexpected job payload: got %+v, want %+v", got, job)
		}

		if delivery.Exchange != inferenceJobExchange {
			t.Errorf(
				"expected exchange %q, got %q",
				inferenceJobExchange,
				delivery.Exchange,
			)
		}

		if delivery.RoutingKey != modelID {
			t.Errorf(
				"expected routing key %q, got %q",
				modelID,
				delivery.RoutingKey,
			)
		}

		if delivery.CorrelationId != taskID {
			t.Errorf(
				"expected correlation ID %q, got %q",
				taskID,
				delivery.CorrelationId,
			)
		}

		if delivery.ContentType != "application/json" {
			t.Errorf(
				"expected content type %q, got %q",
				"application/json",
				delivery.ContentType,
			)
		}

		if delivery.DeliveryMode != 2 {
			t.Errorf(
				"expected persistent delivery mode 2, got %d",
				delivery.DeliveryMode,
			)
		}

	case <-ctx.Done():
		t.Fatalf("timed out waiting for published inference job: %v", ctx.Err())
	}
}

func TestInferenceJobPublisherPublishUnavailable(t *testing.T) {
	publisher := &InferenceJobPublisher{}

	err := publisher.Publish(context.Background(), InferenceJob{
		TaskID:         uuid.NewString(),
		ModelID:        uuid.NewString(),
		ImageReference: "frames/test.png",
	})

	if err == nil {
		t.Fatal("expected error when publisher channel is unavailable")
	}
}
