package messaging

import (
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	inferenceResultExchange   = "visp.inference.results"
	inferenceResultQueue      = "visp.inference.results"
	inferenceResultRoutingKey = "inference.result"
)

// InferenceResultConsumer consumes inference results from RabbitMQ.
type InferenceResultConsumer struct {
	channel *amqp.Channel
}

type InferenceResultDelivery struct {
	Result   InferenceResult
	Err      error
	delivery amqp.Delivery
}

// NewInferenceResultConsumer initializes the inference result consumer.
func NewInferenceResultConsumer(rabbitMQ *RabbitMQ) (*InferenceResultConsumer, error) {
	if rabbitMQ == nil || rabbitMQ.IsClosed() {
		return nil, fmt.Errorf("initialize inference result consumer: RabbitMQ connection is unavailable")
	}

	channel, err := rabbitMQ.connection.Channel()
	if err != nil {
		return nil, fmt.Errorf("open inference result consumer channel: %w", err)
	}

	err = channel.ExchangeDeclare(
		inferenceResultExchange,
		"direct",
		true,  // durable
		false, // auto-delete
		false, // internal
		false, // no-wait
		nil,
	)
	if err != nil {
		channel.Close()
		return nil, fmt.Errorf("declare inference result exchange: %w", err)
	}

	_, err = channel.QueueDeclare(
		inferenceResultQueue,
		true,  // durable
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		nil,
	)
	if err != nil {
		channel.Close()
		return nil, fmt.Errorf("declare inference result queue: %w", err)
	}

	err = channel.QueueBind(
		inferenceResultQueue,
		inferenceResultRoutingKey,
		inferenceResultExchange,
		false, // no-wait
		nil,
	)
	if err != nil {
		channel.Close()
		return nil, fmt.Errorf("bind inference result queue: %w", err)
	}

	return &InferenceResultConsumer{
		channel: channel,
	}, nil
}

// Close closes the consumer's channel.
func (c *InferenceResultConsumer) Close() error {
	if c == nil || c.channel == nil {
		return nil
	}

	if err := c.channel.Close(); err != nil {
		return fmt.Errorf("close inference result consumer channel: %w", err)
	}

	return nil
}
