package messaging

import (
	"context"
	"encoding/json"
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

const inferenceJobExchange = "visp.inference.jobs"

// InferenceJobPublisher publishes inference jobs to RabbitMQ.
type InferenceJobPublisher struct {
	channel *amqp.Channel
}

// NewInferenceJobPublisher initializes the inference job publisher.
func NewInferenceJobPublisher(rabbitMQ *RabbitMQ) (*InferenceJobPublisher, error) {
	if rabbitMQ == nil || rabbitMQ.IsClosed() {
		return nil, fmt.Errorf("initialize inference job publisher: RabbitMQ connection is unavailable")
	}

	channel, err := rabbitMQ.connection.Channel()
	if err != nil {
		return nil, fmt.Errorf("open inference job publisher channel: %w", err)
	}

	err = channel.ExchangeDeclare(
		inferenceJobExchange,
		"direct",
		true,  // durable
		false, // auto-delete
		false, // internal
		false, // no-wait
		nil,
	)
	if err != nil {
		channel.Close()
		return nil, fmt.Errorf("declare inference job exchange: %w", err)
	}

	return &InferenceJobPublisher{
		channel: channel,
	}, nil
}

// Close closes the publisher's channel.
func (p *InferenceJobPublisher) Close() error {
	if p == nil || p.channel == nil {
		return nil
	}

	if err := p.channel.Close(); err != nil {
		return fmt.Errorf("close inference job publisher channel: %w", err)
	}

	return nil
}

// Publish publishes an inference job to the model-specific routing key.
func (p *InferenceJobPublisher) Publish(ctx context.Context, job InferenceJob) error {
	if p == nil || p.channel == nil {
		return fmt.Errorf("publish inference job: publisher is unavailable")
	}

	body, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("encode inference job: %w", err)
	}

	err = p.channel.PublishWithContext(
		ctx,
		inferenceJobExchange,
		job.ModelID,
		false, // mandatory
		false, // immediate (deprecated)
		amqp.Publishing{
			ContentType:   "application/json",
			DeliveryMode:  amqp.Persistent,
			CorrelationId: job.TaskID,
			Body:          body,
		},
	)
	if err != nil {
		return fmt.Errorf("publish inference job: %w", err)
	}

	return nil
}
