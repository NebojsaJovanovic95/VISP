package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var ErrInferenceResultAlreadyExists = errors.New("inference result already exists")

type InferenceResult struct {
	ResultID           string
	TaskID             string
	Status             string
	CompletedAt        time.Time
	ProcessingDuration time.Duration
	DetectionCount     int
	ResultMetadata     []byte
}

type Detection struct {
	DetectionID string
	ResultID    string
	ClassID     int
	ClassName   string
	Confidence  float64
	XMin        float64
	YMin        float64
	Width       float64
	Height      float64
}

// CreateInferenceResult persists an inference result and its detections atomically.
func (db *Database) CreateInferenceResult(ctx context.Context, result InferenceResult, detections []Detection) (InferenceResult, error) {
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return InferenceResult{}, fmt.Errorf("begin inference result transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := createInferenceResult(ctx, tx, &result, detections); err != nil {
		return InferenceResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return InferenceResult{}, fmt.Errorf("commit inference result transaction: %w", err)
	}

	return result, nil
}

// CreateInferenceResultAndCompleteTask persists an inference result and completes its task atomically.
func (db *Database) CreateInferenceResultAndCompleteTask(ctx context.Context, result InferenceResult, detections []Detection, retryCount int) (InferenceResult, error) {
	if retryCount < 0 {
		return InferenceResult{}, fmt.Errorf("complete inference task: retry count cannot be negative")
	}

	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return InferenceResult{}, fmt.Errorf("begin inference result transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := createInferenceResult(ctx, tx, &result, detections); err != nil {
		return InferenceResult{}, err
	}

	tag, err := tx.Exec(ctx, `
		UPDATE inference_tasks
		SET
			status = $2,
			retry_count = $3,
			completed_at = NOW()
		WHERE task_id = $1
	`,
		result.TaskID,
		InferenceTaskStatusCompleted,
		retryCount,
	)
	if err != nil {
		return InferenceResult{}, fmt.Errorf("complete inference task: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return InferenceResult{}, fmt.Errorf("complete inference task: task %s not found", result.TaskID)
	}

	if err := tx.Commit(ctx); err != nil {
		return InferenceResult{}, fmt.Errorf("commit inference result transaction: %w", err)
	}

	return result, nil
}

// GetInferenceResult retrieves an inference result by its ID.
func (db *Database) GetInferenceResult(ctx context.Context, resultID string) (InferenceResult, error) {
	var (
		result           InferenceResult
		processingMicros int64
	)

	err := db.pool.QueryRow(ctx, `
		SELECT
			result_id::text,
			task_id::text,
			status,
			completed_at,
			(EXTRACT(EPOCH FROM processing_duration) * 1000000)::bigint,
			detection_count,
			result_metadata
		FROM inference_results
		WHERE result_id = $1;
	`, resultID).Scan(
		&result.ResultID,
		&result.TaskID,
		&result.Status,
		&result.CompletedAt,
		&processingMicros,
		&result.DetectionCount,
		&result.ResultMetadata,
	)
	if err != nil {
		return InferenceResult{}, fmt.Errorf("get inference result %q: %w", resultID, err)
	}

	result.ProcessingDuration = time.Duration(processingMicros) * time.Microsecond

	return result, nil
}

// GetInferenceResultWithDetections retrieves an inference result and its associated detections.
func (db *Database) GetInferenceResultWithDetections(
	ctx context.Context,
	resultID string,
) (InferenceResult, []Detection, error) {
	result, err := db.GetInferenceResult(ctx, resultID)
	if err != nil {
		return InferenceResult{}, nil, err
	}

	rows, err := db.pool.Query(ctx, `
		SELECT
			detection_id::text,
			result_id::text,
			class_id,
			class_name,
			confidence,
			x_min,
			y_min,
			width,
			height
		FROM detections
		WHERE result_id = $1
		ORDER BY detection_id;
	`, resultID)
	if err != nil {
		return InferenceResult{}, nil, fmt.Errorf(
			"get detections for inference result %q: %w",
			resultID,
			err,
		)
	}
	defer rows.Close()

	detections := make([]Detection, 0)

	for rows.Next() {
		var detection Detection

		if err := rows.Scan(
			&detection.DetectionID,
			&detection.ResultID,
			&detection.ClassID,
			&detection.ClassName,
			&detection.Confidence,
			&detection.XMin,
			&detection.YMin,
			&detection.Width,
			&detection.Height,
		); err != nil {
			return InferenceResult{}, nil, fmt.Errorf(
				"scan detection for inference result %q: %w",
				resultID,
				err,
			)
		}

		detections = append(detections, detection)
	}

	if err := rows.Err(); err != nil {
		return InferenceResult{}, nil, fmt.Errorf(
			"iterate detections for inference result %q: %w",
			resultID,
			err,
		)
	}

	return result, detections, nil
}

func createInferenceResult(ctx context.Context, tx pgx.Tx, result *InferenceResult, detections []Detection) error {
	result.DetectionCount = len(detections)

	err := tx.QueryRow(ctx, `
		INSERT INTO inference_results (
			task_id,
			status,
			completed_at,
			processing_duration,
			detection_count,
			result_metadata
		)
		VALUES (
			$1, $2, $3, $4 * INTERVAL '1 microsecond', $5, $6
		)
		RETURNING result_id::text
	`,
		result.TaskID,
		result.Status,
		result.CompletedAt,
		result.ProcessingDuration.Microseconds(),
		result.DetectionCount,
		result.ResultMetadata,
	).Scan(&result.ResultID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "inference_results_task_id_key" {
			return fmt.Errorf("%w: task %s", ErrInferenceResultAlreadyExists, result.TaskID)
		}

		return fmt.Errorf("create inference result: %w", err)
	}

	for _, detection := range detections {
		_, err := tx.Exec(ctx, `
			INSERT INTO detections (
				result_id,
				class_id,
				class_name,
				confidence,
				x_min,
				y_min,
				width,
				height
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`,
			result.ResultID,
			detection.ClassID,
			detection.ClassName,
			detection.Confidence,
			detection.XMin,
			detection.YMin,
			detection.Width,
			detection.Height,
		)
		if err != nil {
			return fmt.Errorf("create inference detection: %w", err)
		}
	}

	return nil
}
