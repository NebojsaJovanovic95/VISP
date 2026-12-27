package database

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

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
