package server

import (
	"context"
	"fmt"

	"github.com/NebojsaJovanovic95/VISP/internal/messaging"
)

func (s *Server) initializeInferenceResultConsumer() error {
	if s.inferenceResultConsumer != nil {
		return fmt.Errorf("inference result consumer already initialized")
	}

	consumer, err := messaging.NewInferenceResultConsumer(s.rabbitMQ)
	if err != nil {
		return fmt.Errorf("initialize inference result consumer: %w", err)
	}

	s.inferenceResultConsumer = consumer
	return nil
}

func (s *Server) runInferenceResultConsumer(ctx context.Context) error {
	if s.inferenceResultConsumer == nil {
		return fmt.Errorf("run inference result consumer: consumer is not initialized")
	}

	deliveries, err := s.inferenceResultConsumer.Consume(ctx)
	if err != nil {
		return fmt.Errorf("start inference result consumption: %w", err)
	}

	fmt.Println("Inference result consumer started")

	for {
		select {
		case <-ctx.Done():
			fmt.Println("Inference result consumer stopped")
			return nil

		case delivery, ok := <-deliveries:
			if !ok {
				if ctx.Err() != nil {
					return nil
				}
				return fmt.Errorf("inference result delivery channel closed unexpectedly")
			}

			if delivery.Err != nil {
				fmt.Printf("Invalid inference result message: %v\n", delivery.Err)

				if err := delivery.Reject(false); err != nil {
					return fmt.Errorf("reject invalid inference result: %w", err)
				}

				continue
			}

			if err := validateInferenceResult(delivery); err != nil {
				fmt.Printf("Invalid inference result: %v\n", err)

				if rejectErr := delivery.Reject(false); rejectErr != nil {
					return fmt.Errorf("reject invalid inference result: %w", rejectErr)
				}

				continue
			}

			fmt.Printf("Inference result received: task_id=%s\n", delivery.Result.TaskID)
		}
	}
}

func validateInferenceResult(delivery messaging.InferenceResultDelivery) error {
	if delivery.Result.TaskID == "" {
		return fmt.Errorf("inference result is missing task_id")
	}

	correlationID := delivery.CorrelationID()
	if correlationID == "" {
		return fmt.Errorf("inference result is missing AMQP correlation ID")
	}

	if delivery.Result.TaskID != correlationID {
		return fmt.Errorf(
			"inference result task_id %q does not match AMQP correlation ID %q",
			delivery.Result.TaskID,
			correlationID,
		)
	}

	return nil
}
