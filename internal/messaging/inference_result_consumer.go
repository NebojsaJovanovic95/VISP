package messaging

import (
	"context"
	"encoding/json"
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
	channel   *amqp.Channel
	queueName string
}

// InferenceResultDelivery represents a delivered inference result and its decoding error, if any.
type InferenceResultDelivery struct {
	Result   InferenceResult
	Headers  amqp.Table
	Err      error
	delivery amqp.Delivery
}

// NewInferenceResultConsumer initializes the inference result consumer.
func NewInferenceResultConsumer(rabbitMQ *RabbitMQ) (*InferenceResultConsumer, error) {
	return newInferenceResultConsumer(
		rabbitMQ,
		inferenceResultQueue,
		inferenceResultRoutingKey,
	)
}

// NewInferenceResultConsumerWithQueue initializes the inference result consumer with custom queueName and routingKey
// Needed for testing
func NewInferenceResultConsumerWithQueue(
	rabbitMQ *RabbitMQ,
	queueName string,
	routingKey string,
) (*InferenceResultConsumer, error) {
	return newInferenceResultConsumer(rabbitMQ, queueName, routingKey)
}

// newInferenceResultConsumer initializes a consumer for the specified result queue.
func newInferenceResultConsumer(
	rabbitMQ *RabbitMQ,
	queueName string,
	routingKey string,
) (*InferenceResultConsumer, error) {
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
		queueName,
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
		queueName,
		routingKey,
		inferenceResultExchange,
		false, // no-wait
		nil,
	)
	if err != nil {
		channel.Close()
		return nil, fmt.Errorf("bind inference result queue: %w", err)
	}

	return &InferenceResultConsumer{
		channel:   channel,
		queueName: queueName,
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

// Consume registers a consumer and returns incoming inference result deliveries.
func (c *InferenceResultConsumer) Consume(ctx context.Context) (<-chan InferenceResultDelivery, error) {
	if c == nil || c.channel == nil {
		return nil, fmt.Errorf("consume inference results: consumer is unavailable")
	}

	deliveries, err := c.channel.ConsumeWithContext(
		ctx,
		c.queueName,
		"",
		false, // auto-ack
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("register inference result consumer: %w", err)
	}

	results := make(chan InferenceResultDelivery)

	go func() {
		defer close(results)

		for delivery := range deliveries {
			var result InferenceResult
			err := json.Unmarshal(delivery.Body, &result)

			resultDelivery := InferenceResultDelivery{
				Result:   result,
				Headers:  delivery.Headers,
				Err:      err,
				delivery: delivery,
			}

			select {
			case results <- resultDelivery:
			case <-ctx.Done():
				// Keep draining deliveries until RabbitMQ closes the channel.
			}
		}
	}()

	return results, nil
}

// Ack acknowledges the inference result delivery.
func (d *InferenceResultDelivery) Ack() error {
	if d == nil || d.delivery.Acknowledger == nil {
		return fmt.Errorf("acknowledge inference result: delivery is unavailable")
	}

	if err := d.delivery.Ack(false); err != nil {
		return fmt.Errorf("acknowledge inference result: %w", err)
	}

	return nil
}

// Reject rejects the inference result delivery.
func (d *InferenceResultDelivery) Reject(requeue bool) error {
	if d == nil || d.delivery.Acknowledger == nil {
		return fmt.Errorf("reject inference result: delivery is unavailable")
	}

	if err := d.delivery.Reject(requeue); err != nil {
		return fmt.Errorf("reject inference result: %w", err)
	}

	return nil
}

// CorrelationID returns the AMQP correlation ID of the delivery.
func (d *InferenceResultDelivery) CorrelationID() string {
	if d == nil {
		return ""
	}

	return d.delivery.CorrelationId
}
