package messaging

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/google/uuid"
)

func TestInferenceResultConsumerIntegration(t *testing.T) {
	if os.Getenv("VISP_RABBITMQ_INTEGRATION_TEST") != "1" {
		t.Skip("set VISP_RABBITMQ_INTEGRATION_TEST=1 to run RabbitMQ integration tests")
	}

	_, cancel := context.WithTimeout(context.Background(), 10*time.Second)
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

	consumer, err := newInferenceResultConsumer(rabbitMQ, queueName)
	if err != nil {
		t.Fatalf("initialize inference result consumer: %v", err)
	}
	defer consumer.Close()
}
