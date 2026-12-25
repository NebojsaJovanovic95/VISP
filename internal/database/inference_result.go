package database

import (
	"context"
	"encoding/json"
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

// DetectionQuery defines optional filters for historical detection retrieval.
type DetectionQuery struct {
	CameraID       string
	From           *time.Time
	To             *time.Time
	ClassID        *int
	ClassName      string
	MinConfidence  *float64
	ModelID        string
	SubscriptionID string
}

// DetectionRecord represents a detection with its historical inference context.
type DetectionRecord struct {
	Detection
	CameraID             string    `json:"camera_id"`
	ImageID              string    `json:"image_id"`
	ImageReference       string    `json:"image_reference"`
	CapturedAt           time.Time `json:"captured_at"`
	TaskID               string    `json:"task_id"`
	CameraSubscriptionID string    `json:"camera_subscription_id"`
	ModelID              string    `json:"model_id"`
	SubscriptionID       string    `json:"subscription_id"`
	ModelSnapshot        json.RawMessage
	SubscriptionSnapshot json.RawMessage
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
		ORDER BY
			class_id,
			detection_id;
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

// ListDetections retrieves detections matching the supplied filters.
func (db *Database) ListDetections(
	ctx context.Context,
	query DetectionQuery,
) ([]DetectionRecord, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT
			d.detection_id::text,
			d.result_id::text,
			d.class_id,
			d.class_name,
			d.confidence,
			d.x_min,
			d.y_min,
			d.width,
			d.height,
			i.camera_id::text,
			i.image_id::text,
			i.image_reference::text,
			i.captured_at,
			t.task_id::text,
			t.camera_subscription_id::text,
			t.model_id::text,
			cs.subscription_id::text,
			t.model_snapshot,
			t.subscription_snapshot
		FROM detections d
		JOIN inference_results r
			ON r.result_id = d.result_id
		JOIN inference_tasks t
			ON t.task_id = r.task_id
		JOIN images i
			ON i.image_id = t.image_id
		JOIN camera_subscriptions cs
			ON cs.camera_subscription_id = t.camera_subscription_id
		WHERE
			($1 = '' OR i.camera_id::text = $1)
			AND ($2::timestamptz IS NULL OR i.captured_at >= $2)
			AND ($3::timestamptz IS NULL OR i.captured_at < $3)
			AND ($4::integer IS NULL OR d.class_id = $4)
			AND ($5 = '' OR d.class_name = $5)
			AND ($6::double precision IS NULL OR d.confidence >= $6)
			AND ($7 = '' OR t.model_id::text = $7)
			AND ($8 = '' OR cs.subscription_id::text = $8)
		ORDER BY
			i.captured_at DESC,
			d.class_id,
			d.detection_id;
	`,
		query.CameraID,
		query.From,
		query.To,
		query.ClassID,
		query.ClassName,
		query.MinConfidence,
		query.ModelID,
		query.SubscriptionID,
	)
	if err != nil {
		return nil, fmt.Errorf("list detections: %w", err)
	}
	defer rows.Close()

	records := make([]DetectionRecord, 0)

	for rows.Next() {
		var record DetectionRecord

		if err := rows.Scan(
			&record.Detection.DetectionID,
			&record.Detection.ResultID,
			&record.Detection.ClassID,
			&record.Detection.ClassName,
			&record.Detection.Confidence,
			&record.Detection.XMin,
			&record.Detection.YMin,
			&record.Detection.Width,
			&record.Detection.Height,
			&record.CameraID,
			&record.ImageID,
			&record.ImageReference,
			&record.CapturedAt,
			&record.TaskID,
			&record.CameraSubscriptionID,
			&record.ModelID,
			&record.SubscriptionID,
			&record.ModelSnapshot,
			&record.SubscriptionSnapshot,
		); err != nil {
			return nil, fmt.Errorf("scan detection record: %w", err)
		}

		records = append(records, record)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate detection records: %w", err)
	}

	return records, nil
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
