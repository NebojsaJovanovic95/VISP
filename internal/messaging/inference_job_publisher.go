package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	inferenceJobExchange    = "visp.inference.jobs"
	inferenceJobQueuePrefix = "visp.inference.jobs."
)

// InferenceJobPublisher publishes inference jobs to RabbitMQ.
type InferenceJobPublisher struct {
	channel       *amqp.Channel
	confirmations <-chan amqp.Confirmation
	mu            sync.Mutex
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

	confirmations := channel.NotifyPublish(make(chan amqp.Confirmation, 1))

	if err := channel.Confirm(false); err != nil {
		channel.Close()
		return nil, fmt.Errorf("enable publisher confirms: %w", err)
	}

	return &InferenceJobPublisher{
		channel:       channel,
		confirmations: confirmations,
	}, nil
}

// Close closes the publisher's channel.
func (p *InferenceJobPublisher) Close() error {
	if p == nil {
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	return p.closeLocked()
}

// closeLocked closes the channel and invalidates the publisher.
// The caller must hold p.mu.
func (p *InferenceJobPublisher) closeLocked() error {
	if p.channel == nil {
		return nil
	}

	channel := p.channel

	p.channel = nil
	p.confirmations = nil

	if err := channel.Close(); err != nil {
		return fmt.Errorf("close inference job publisher channel: %w", err)
	}

	return nil
}

// Publish publishes an inference job and waits for RabbitMQ's confirmation.
func (p *InferenceJobPublisher) Publish(ctx context.Context, job InferenceJob) error {
	if p == nil {
		return fmt.Errorf("publish inference job: publisher is unavailable")
	}

	body, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("encode inference job: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.channel == nil || p.channel.IsClosed() {
		_ = p.closeLocked()
		return fmt.Errorf("publish inference job: publisher is unavailable")
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("publish inference job: %w", err)
	}

	err = p.channel.PublishWithContext(
		ctx,
		inferenceJobExchange,
		job.ModelID,
		false, // mandatory; routing guarantees are handled separately
		false, // immediate (deprecated)
		amqp.Publishing{
			ContentType:   "application/json",
			DeliveryMode:  amqp.Persistent,
			CorrelationId: job.TaskID,
			Body:          body,
		},
	)
	if err != nil {
		closeErr := p.closeLocked()
		return errors.Join(
			fmt.Errorf("publish inference job: %w", err),
			closeErr,
		)
	}

	select {
	case confirmation, ok := <-p.confirmations:
		if !ok {
			closeErr := p.closeLocked()
			return errors.Join(
				fmt.Errorf("publish inference job: RabbitMQ confirmation channel closed"),
				closeErr,
			)
		}

		if !confirmation.Ack {
			return fmt.Errorf(
				"publish inference job %s: RabbitMQ negatively acknowledged delivery tag %d",
				job.TaskID,
				confirmation.DeliveryTag,
			)
		}

		return nil

	case <-ctx.Done():
		// The message may already have reached RabbitMQ. Discard this channel
		// so a late confirmation cannot be mistaken for a later publication.
		closeErr := p.closeLocked()

		return errors.Join(
			fmt.Errorf("wait for inference job confirmation: %w", ctx.Err()),
			closeErr,
		)
	}
}

// inferenceJobQueueName returns the queue name associated with a model.
func inferenceJobQueueName(modelID string) string {
	return inferenceJobQueuePrefix + modelID
}

// DeclareModelQueue declares and binds a durable inference job queue
// for the specified model.
func (p *InferenceJobPublisher) DeclareModelQueue(modelID string) error {
	if p == nil {
		return fmt.Errorf("declare model queue: publisher is unavailable")
	}

	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return fmt.Errorf("declare model queue: model ID is required")
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.channel == nil || p.channel.IsClosed() {
		_ = p.closeLocked()
		return fmt.Errorf("declare model queue: publisher is unavailable")
	}

	queue, err := p.channel.QueueDeclare(
		inferenceJobQueueName(modelID),
		true,  // durable
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		nil,
	)
	if err != nil {
		return fmt.Errorf("declare inference job queue for model %s: %w", modelID, err)
	}

	err = p.channel.QueueBind(
		queue.Name,
		modelID,
		inferenceJobExchange,
		false, // no-wait
		nil,
	)
	if err != nil {
		return fmt.Errorf("bind inference job queue for model %s: %w", modelID, err)
	}

	return nil
}
