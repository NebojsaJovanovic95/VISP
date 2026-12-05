package server

import (
	"context"
	"errors"
	"fmt"

	"github.com/NebojsaJovanovic95/VISP/internal/database"
	"github.com/NebojsaJovanovic95/VISP/internal/messaging"
	amqp "github.com/rabbitmq/amqp091-go"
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
			for range deliveries {
				// Drain remaining deliveries until the consumer is cancelled.
			}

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

			if err := validateInferenceResult(delivery.Result, delivery.CorrelationID()); err != nil {
				fmt.Printf("Invalid inference result: %v\n", err)

				if rejectErr := delivery.Reject(false); rejectErr != nil {
					return fmt.Errorf("reject invalid inference result: %w", rejectErr)
				}
				continue
			}

			switch delivery.Result.Status {
			case "completed":
				err := s.persistInferenceResult(ctx, delivery.Result)
				if errors.Is(err, database.ErrInferenceResultAlreadyExists) {
					fmt.Printf("Duplicate inference result: task_id=%s\n", delivery.Result.TaskID)
				} else if err != nil {
					return fmt.Errorf("process inference result for task %s: %w", delivery.Result.TaskID, err)
				}

			case "failed":
				reason := inferenceFailureReason(delivery.Headers)

				if err := s.db.UpdateInferenceTaskStatus(ctx, delivery.Result.TaskID, database.InferenceTaskStatusFailed); err != nil {
					return fmt.Errorf("mark inference task %s as failed: %w", delivery.Result.TaskID, err)
				}

				fmt.Printf("Inference task failed: task_id=%s reason=%s\n", delivery.Result.TaskID, reason)
			default:
				fmt.Printf("Unsupported inference result status: task_id=%s status=%s\n", delivery.Result.TaskID, delivery.Result.Status)

				if err := delivery.Reject(false); err != nil {
					return fmt.Errorf("reject unsupported inference result: %w", err)
				}
				continue
			}

			if err := delivery.Ack(); err != nil {
				return fmt.Errorf("ack inference result for task %s: %w", delivery.Result.TaskID, err)
			}
		}
	}
}

func validateInferenceResult(result messaging.InferenceResult, correlationID string) error {
	if result.TaskID == "" {
		return fmt.Errorf("inference result is missing task_id")
	}

	if correlationID == "" {
		return fmt.Errorf("inference result is missing AMQP correlation ID")
	}

	if result.TaskID != correlationID {
		return fmt.Errorf("inference result task_id %q does not match AMQP correlation ID %q", result.TaskID, correlationID)
	}

	return nil
}

func (s *Server) persistInferenceResult(ctx context.Context, result messaging.InferenceResult) error {
	if result.Status != "completed" {
		return fmt.Errorf("persist inference result: unsupported result status %q", result.Status)
	}

	databaseResult := database.InferenceResult{
		TaskID:             result.TaskID,
		Status:             result.Status,
		CompletedAt:        result.CompletedAt,
		ProcessingDuration: result.ProcessingDuration,
	}

	detections := make([]database.Detection, 0, len(result.Detections))

	for _, detection := range result.Detections {
		detections = append(detections, database.Detection{
			ClassID:    detection.ClassID,
			ClassName:  detection.ClassName,
			Confidence: detection.Confidence,
			XMin:       detection.XMin,
			YMin:       detection.YMin,
			Width:      detection.Width,
			Height:     detection.Height,
		})
	}

	if _, err := s.db.CreateInferenceResultAndCompleteTask(ctx, databaseResult, detections, 0); err != nil {
		return fmt.Errorf("persist inference result for task %s: %w", result.TaskID, err)
	}

	return nil
}

func inferenceFailureReason(headers amqp.Table) string {
	reason, ok := headers["failure_reason"].(string)
	if !ok || reason == "" {
		return "unspecified inference failure"
	}

	return reason
}
