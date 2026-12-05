package messaging

import (
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

// RabbitMQ holds the connection to the RabbitMQ broker.
type RabbitMQ struct {
	connection *amqp.Connection
}

// NewRabbitMQ establishes a connection to the RabbitMQ broker.
func NewRabbitMQ(url string) (*RabbitMQ, error) {
	connection, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("connect to RabbitMQ: %w", err)
	}

	return &RabbitMQ{
		connection: connection,
	}, nil
}

// Close closes the RabbitMQ connection.
func (r *RabbitMQ) Close() error {
	if r == nil || r.connection == nil {
		return nil
	}

	if err := r.connection.Close(); err != nil {
		return fmt.Errorf("close RabbitMQ connection: %w", err)
	}

	return nil
}

// IsClosed reports whether the RabbitMQ connection is closed.
func (r *RabbitMQ) IsClosed() bool {
	return r == nil || r.connection == nil || r.connection.IsClosed()
}

// DeleteQueue deletes the queue from RabbitMQ
func DeleteQueue(rabbitMQ *RabbitMQ, queueName string) error {
	if rabbitMQ == nil || rabbitMQ.connection == nil {
		return fmt.Errorf("RabbitMQ connection is nil")
	}

	channel, err := rabbitMQ.connection.Channel()
	if err != nil {
		return fmt.Errorf("open queue deletion channel: %w", err)
	}
	defer channel.Close()

	_, err = channel.QueueDelete(queueName, false, false, false)
	if err != nil {
		return fmt.Errorf("delete queue %q: %w", queueName, err)
	}

	return nil
}
