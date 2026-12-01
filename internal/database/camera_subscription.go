package database

import (
	"context"
	"fmt"
	"time"
)

type CameraSubscriptionDetails struct {
	CameraSubscriptionID string

	CameraID   string
	CameraName string

	SubscriptionID    string
	SubscriptionName  string
	InferenceSchedule []byte
	SavingPolicy      []byte
	MaxImageAge       *time.Duration

	ModelID        string
	ModelName      string
	ModelReference string
	ModelType      string
	ModelVersion   string

	LastTaskCreatedAt *time.Time
}

// GetCameraSubscriptionDetailsByCameraID retrieves active CameraSubscription
// assignments for a camera, including their Subscription, Model, and latest
// inference task information.
func (db *Database) GetCameraSubscriptionDetailsByCameraID(
	ctx context.Context,
	cameraID string,
) ([]CameraSubscriptionDetails, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT
			cs.camera_subscription_id::text,
			cs.camera_id::text,
			c.camera_name,
			s.subscription_id::text,
			s.subscription_name,
			s.inference_schedule,
			s.saving_policy,
			s.max_image_age,
			m.model_id::text,
			m.model_name,
			m.model_reference,
			m.model_type,
			m.version,
			latest_task.created_at
		FROM camera_subscriptions cs
		JOIN cameras c
			ON c.camera_id = cs.camera_id
		JOIN subscriptions s
			ON s.subscription_id = cs.subscription_id
		JOIN models m
			ON m.model_id = s.model_id
		LEFT JOIN LATERAL (
			SELECT
				it.created_at
			FROM inference_tasks it
			WHERE it.camera_subscription_id = cs.camera_subscription_id
			ORDER BY
				it.created_at DESC,
				it.task_id DESC
			LIMIT 1
		) latest_task ON TRUE
		WHERE cs.camera_id = $1
			AND cs.status = 'active'
			AND s.status = 'active'
			AND m.status = 'active'
		ORDER BY cs.camera_subscription_id
	`, cameraID)
	if err != nil {
		return nil, fmt.Errorf("get camera subscription details: %w", err)
	}
	defer rows.Close()

	assignments := make([]CameraSubscriptionDetails, 0)

	for rows.Next() {
		var assignment CameraSubscriptionDetails

		err := rows.Scan(
			&assignment.CameraSubscriptionID,
			&assignment.CameraID,
			&assignment.CameraName,
			&assignment.SubscriptionID,
			&assignment.SubscriptionName,
			&assignment.InferenceSchedule,
			&assignment.SavingPolicy,
			&assignment.MaxImageAge,
			&assignment.ModelID,
			&assignment.ModelName,
			&assignment.ModelReference,
			&assignment.ModelType,
			&assignment.ModelVersion,
			&assignment.LastTaskCreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan camera subscription details: %w", err)
		}

		assignments = append(assignments, assignment)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate camera subscription details: %w", err)
	}

	return assignments, nil
}
