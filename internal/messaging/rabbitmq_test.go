package messaging

import "testing"

func TestNewRabbitMQInvalidURL(t *testing.T) {
	_, err := NewRabbitMQ("not-a-valid-amqp-url")
	if err == nil {
		t.Fatal("expected connection error, got nil")
	}
}

func TestNewRabbitMQUnreachableBroker(t *testing.T) {
	_, err := NewRabbitMQ("amqp://guest:guest@localhost:1/")
	if err == nil {
		t.Fatal("expected connection error, got nil")
	}
}

func TestDeleteQueueNilRabbitMQ(t *testing.T) {
	err := DeleteQueue(nil, "test-queue")
	if err == nil {
		t.Fatal("expected error for nil RabbitMQ, got nil")
	}
}

func TestDeleteQueueNilConnection(t *testing.T) {
	rabbitMQ := &RabbitMQ{}

	err := DeleteQueue(rabbitMQ, "test-queue")
	if err == nil {
		t.Fatal("expected error for nil RabbitMQ connection, got nil")
	}
}
