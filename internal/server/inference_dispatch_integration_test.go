package server

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/NebojsaJovanovic95/VISP/internal/messaging"
	amqp "github.com/rabbitmq/amqp091-go"
)

func TestInitializeInferenceJobDispatch(t *testing.T) {
	if os.Getenv("VISP_RABBITMQ_INTEGRATION_TEST") != "1" {
		t.Skip("RabbitMQ integration test is not enabled")
	}

	_, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}

	rabbitMQ, err := messaging.NewRabbitMQ(cfg.RabbitMQ.URL)
	if err != nil {
		t.Fatalf("connect to RabbitMQ: %v", err)
	}
	defer rabbitMQ.Close()

	s := &Server{
		rabbitMQ: rabbitMQ,
	}

	if err := s.initializeInferenceJobDispatch(); err != nil {
		t.Fatalf("initialize inference job dispatch: %v", err)
	}
	defer s.inferenceJobPublisher.Close()

	if s.inferenceJobPublisher == nil {
		t.Fatal("expected inference job publisher to be initialized")
	}

	// Initializing an already initialized dispatcher should fail.
	if err := s.initializeInferenceJobDispatch(); err == nil {
		t.Fatal("expected error when initializing inference job dispatch twice")
	}

	// Use a separate connection to verify the queue exists.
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

	queueName := "visp.inference.jobs." + initialInferenceModelID

	queue, err := channel.QueueDeclarePassive(
		queueName,
		false, // durable (ignored for passive declaration)
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		nil,
	)
	if err != nil {
		t.Fatalf("inspect initial model queue: %v", err)
	}

	if queue.Name != queueName {
		t.Errorf("expected queue name %q, got %q", queueName, queue.Name)
	}
}
