package server

import (
	"context"
	"fmt"

	"github.com/NebojsaJovanovic95/VISP/internal/database"
	"github.com/NebojsaJovanovic95/VISP/internal/messaging"
)

// initialInferenceModelID identifies the initial inference model.
//
// This temporary constant will be replaced by database-backed model
// retrieval when model management is implemented.
const initialInferenceModelID = "00000000-0000-4000-8000-000000000001"

// initializeInferenceJobDispatch initializes the inference job publisher
// and declares the queue for the initial inference model.
func (s *Server) initializeInferenceJobDispatch() error {
	if s.inferenceJobPublisher != nil {
		return fmt.Errorf("initialize inference job dispatch: already initialized")
	}

	publisher, err := messaging.NewInferenceJobPublisher(s.rabbitMQ)
	if err != nil {
		return fmt.Errorf("initialize inference job publisher: %w", err)
	}

	if err := publisher.DeclareModelQueue(initialInferenceModelID); err != nil {
		_ = publisher.Close()

		return fmt.Errorf("initialize inference queue for model %s: %w", initialInferenceModelID, err)
	}

	s.inferenceJobPublisher = publisher

	return nil
}

// dispatchInferenceTasks publishes newly created inference tasks to RabbitMQ.
func (s *Server) dispatchInferenceTasks(ctx context.Context, tasks []database.InferenceTask) error {
	if len(tasks) == 0 {
		return nil
	}

	if s.inferenceJobPublisher == nil {
		return fmt.Errorf("dispatch inference tasks: publisher is not initialized")
	}

	imageReferences := make(map[string]string)

	for _, task := range tasks {
		imageReference, exists := imageReferences[task.ImageID]

		if !exists {
			image, err := s.db.GetImage(ctx, task.ImageID)
			if err != nil {
				return fmt.Errorf("retrieve image for inference task %s: %w", task.TaskID, err)
			}

			if !image.FileAvailable {
				return fmt.Errorf("dispatch inference task %s: image %s is unavailable", task.TaskID, task.ImageID)
			}

			imageReference = image.ImageReference
			imageReferences[task.ImageID] = imageReference
		}

		job := messaging.InferenceJob{
			TaskID:         task.TaskID,
			ModelID:        task.ModelID,
			ImageReference: imageReference,
		}

		if err := s.inferenceJobPublisher.Publish(ctx, job); err != nil {
			return fmt.Errorf("publish inference job for task %s: %w", task.TaskID, err)
		}

		if err := s.db.UpdateInferenceTaskStatus(
			ctx,
			task.TaskID,
			database.InferenceTaskStatusSubmitted,
		); err != nil {
			return fmt.Errorf("inference job for task %s was acknowledged by RabbitMQ, but its database status could not be updated: %w", task.TaskID, err)
		}
	}

	return nil
}
