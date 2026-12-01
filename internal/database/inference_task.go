package database

import (
	"context"
	"fmt"
	"time"
)

const (
	InferenceTaskStatusPending   = "pending"
	InferenceTaskStatusSubmitted = "submitted"
	InferenceTaskStatusCompleted = "completed"
	InferenceTaskStatusFailed    = "failed"
)

type InferenceTask struct {
	TaskID               string
	ImageID              string
	CameraSubscriptionID string
	ModelID              string
	SubscriptionSnapshot []byte
	ModelSnapshot        []byte
	Status               string
	CreatedAt            time.Time
	SubmittedAt          *time.Time
	CompletedAt          *time.Time
	RetryCount           int
}

// CreateInferenceTask creates a new inference task with pending status.
func (db *Database) CreateInferenceTask(ctx context.Context, task InferenceTask) (InferenceTask, error) {
	err := db.pool.QueryRow(ctx, `
		INSERT INTO inference_tasks (
			image_id,
			camera_subscription_id,
			model_id,
			subscription_snapshot,
			model_snapshot,
			status
		)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING
			task_id::text,
			created_at,
			retry_count
	`,
		task.ImageID,
		task.CameraSubscriptionID,
		task.ModelID,
		task.SubscriptionSnapshot,
		task.ModelSnapshot,
		InferenceTaskStatusPending,
	).Scan(
		&task.TaskID,
		&task.CreatedAt,
		&task.RetryCount,
	)
	if err != nil {
		return InferenceTask{}, fmt.Errorf("create inference task: %w", err)
	}

	task.Status = InferenceTaskStatusPending

	return task, nil
}

// GetInferenceTask retrieves an inference task by its ID.
func (db *Database) GetInferenceTask(ctx context.Context, taskID string) (InferenceTask, error) {
	var task InferenceTask

	err := db.pool.QueryRow(ctx, `
		SELECT
			task_id::text,
			image_id::text,
			camera_subscription_id::text,
			model_id::text,
			subscription_snapshot,
			model_snapshot,
			status,
			created_at,
			submitted_at,
			completed_at,
			retry_count
		FROM inference_tasks
		WHERE task_id = $1
	`, taskID).Scan(
		&task.TaskID,
		&task.ImageID,
		&task.CameraSubscriptionID,
		&task.ModelID,
		&task.SubscriptionSnapshot,
		&task.ModelSnapshot,
		&task.Status,
		&task.CreatedAt,
		&task.SubmittedAt,
		&task.CompletedAt,
		&task.RetryCount,
	)
	if err != nil {
		return InferenceTask{}, fmt.Errorf("get inference task: %w", err)
	}

	return task, nil
}

// UpdateInferenceTaskStatus updates an inference task's lifecycle status.
func (db *Database) UpdateInferenceTaskStatus(ctx context.Context, taskID, status string) error {
	switch status {
	case InferenceTaskStatusPending,
		InferenceTaskStatusSubmitted,
		InferenceTaskStatusCompleted,
		InferenceTaskStatusFailed:
	default:
		return fmt.Errorf("update inference task status: invalid status %q", status)
	}

	tag, err := db.pool.Exec(ctx, `
		UPDATE inference_tasks
		SET
			status = $2,
			submitted_at = CASE
				WHEN $2 = $5 THEN COALESCE(submitted_at, NOW())
				ELSE submitted_at
			END,
			completed_at = CASE
				WHEN $2 IN ($3, $4) THEN COALESCE(completed_at, NOW())
				ELSE NULL
			END
		WHERE task_id = $1
	`,
		taskID,
		status,
		InferenceTaskStatusCompleted,
		InferenceTaskStatusFailed,
		InferenceTaskStatusSubmitted,
	)
	if err != nil {
		return fmt.Errorf("update inference task status: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update inference task status: task %s not found", taskID)
	}

	return nil
}

// UpdateInferenceTaskRetryCount records the task's retry count.
func (db *Database) UpdateInferenceTaskRetryCount(ctx context.Context, taskID string, retryCount int) error {
	if retryCount < 0 {
		return fmt.Errorf("update inference task retry count: retry count cannot be negative")
	}

	tag, err := db.pool.Exec(ctx, `
		UPDATE inference_tasks
		SET retry_count = $2
		WHERE task_id = $1
	`, taskID, retryCount)
	if err != nil {
		return fmt.Errorf("update inference task retry count: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update inference task retry count: task %s not found", taskID)
	}

	return nil
}
