package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type inferenceSchedule struct {
	Type     string `json:"type"`
	Interval string `json:"interval"`
}

type inferenceSubscriptionSnapshot struct {
	SubscriptionID    string          `json:"subscription_id"`
	SubscriptionName  string          `json:"subscription_name"`
	InferenceSchedule json.RawMessage `json:"inference_schedule"`
	SavingPolicy      json.RawMessage `json:"saving_policy"`
	MaxImageAge       *string         `json:"max_image_age"`
}

type inferenceModelSnapshot struct {
	ModelID        string `json:"model_id"`
	ModelName      string `json:"model_name"`
	ModelReference string `json:"model_reference"`
	ModelType      string `json:"model_type"`
	Version        string `json:"version"`
}

// isInferenceDue determines whether a CameraSubscription is due for inference.
func isInferenceDue(
	scheduleJSON []byte,
	lastTaskCreatedAt *time.Time,
	now time.Time,
) (bool, error) {
	var schedule inferenceSchedule

	if err := json.Unmarshal(scheduleJSON, &schedule); err != nil {
		return false, fmt.Errorf("decode inference schedule: %w", err)
	}

	if schedule.Type != "interval" {
		return false, fmt.Errorf(
			"unsupported inference schedule type %q",
			schedule.Type,
		)
	}

	interval, err := time.ParseDuration(schedule.Interval)
	if err != nil {
		return false, fmt.Errorf(
			"parse inference schedule interval %q: %w",
			schedule.Interval,
			err,
		)
	}

	if interval <= 0 {
		return false, fmt.Errorf("inference schedule interval must be positive")
	}

	if lastTaskCreatedAt == nil {
		return true, nil
	}

	nextDueAt := lastTaskCreatedAt.Add(interval)

	return !now.Before(nextDueAt), nil
}

// isImageWithinMaxAge determines whether an image satisfies the
// CameraSubscription's maximum image age.
func isImageWithinMaxAge(
	capturedAt time.Time,
	maxImageAge *time.Duration,
	now time.Time,
) bool {
	if maxImageAge == nil {
		return true
	}

	return now.Sub(capturedAt) <= *maxImageAge
}

// buildInferenceTaskSnapshots creates immutable configuration snapshots
// for an inference task.
func buildInferenceTaskSnapshots(
	assignment database.CameraSubscriptionDetails,
) ([]byte, []byte, error) {
	var maxImageAge *string

	if assignment.MaxImageAge != nil {
		value := assignment.MaxImageAge.String()
		maxImageAge = &value
	}

	subscriptionSnapshot, err := json.Marshal(inferenceSubscriptionSnapshot{
		SubscriptionID:    assignment.SubscriptionID,
		SubscriptionName:  assignment.SubscriptionName,
		InferenceSchedule: json.RawMessage(assignment.InferenceSchedule),
		SavingPolicy:      json.RawMessage(assignment.SavingPolicy),
		MaxImageAge:       maxImageAge,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal subscription snapshot: %w", err)
	}

	modelSnapshot, err := json.Marshal(inferenceModelSnapshot{
		ModelID:        assignment.ModelID,
		ModelName:      assignment.ModelName,
		ModelReference: assignment.ModelReference,
		ModelType:      assignment.ModelType,
		Version:        assignment.ModelVersion,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal model snapshot: %w", err)
	}

	return subscriptionSnapshot, modelSnapshot, nil
}

// scheduleInferenceForCamera evaluates active CameraSubscriptions for a camera
// and creates inference tasks for assignments that are due and have an eligible image.
func (s *Server) scheduleInferenceForCamera(
	ctx context.Context,
	cameraID string,
) ([]database.InferenceTask, error) {
	assignments, err := s.db.GetCameraSubscriptionDetailsByCameraID(ctx, cameraID)
	if err != nil {
		return nil, fmt.Errorf("get camera subscription details: %w", err)
	}

	if len(assignments) == 0 {
		return []database.InferenceTask{}, nil
	}

	image, err := s.db.GetLatestAvailableImageByCameraID(ctx, cameraID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []database.InferenceTask{}, nil
		}

		return nil, fmt.Errorf("get latest available image: %w", err)
	}

	now := time.Now()

	tasks := make([]database.InferenceTask, 0, len(assignments))
	var schedulingErrors []error

	for _, assignment := range assignments {
		due, err := isInferenceDue(
			assignment.InferenceSchedule,
			assignment.LastTaskCreatedAt,
			now,
		)
		if err != nil {
			schedulingErrors = append(
				schedulingErrors,
				fmt.Errorf(
					"evaluate schedule for camera subscription %s: %w",
					assignment.CameraSubscriptionID,
					err,
				),
			)
			continue
		}

		if !due {
			continue
		}

		if !isImageWithinMaxAge(image.CapturedAt, assignment.MaxImageAge, now) {
			continue
		}

		subscriptionSnapshot, modelSnapshot, err := buildInferenceTaskSnapshots(assignment)
		if err != nil {
			schedulingErrors = append(
				schedulingErrors,
				fmt.Errorf(
					"build snapshots for camera subscription %s: %w",
					assignment.CameraSubscriptionID,
					err,
				),
			)
			continue
		}

		task, err := s.db.CreateInferenceTask(ctx, database.InferenceTask{
			ImageID:              image.ImageID,
			CameraSubscriptionID: assignment.CameraSubscriptionID,
			ModelID:              assignment.ModelID,
			SubscriptionSnapshot: subscriptionSnapshot,
			ModelSnapshot:        modelSnapshot,
		})
		if err != nil {
			if isDuplicateInferenceTaskError(err) {
				continue
			}

			schedulingErrors = append(
				schedulingErrors,
				fmt.Errorf(
					"create inference task for camera subscription %s: %w",
					assignment.CameraSubscriptionID,
					err,
				),
			)
			continue
		}

		tasks = append(tasks, task)
	}

	return tasks, errors.Join(schedulingErrors...)
}

// isDuplicateInferenceTaskError reports whether the task already exists
// for the same image and CameraSubscription.
func isDuplicateInferenceTaskError(err error) bool {
	var pgErr *pgconn.PgError

	return errors.As(err, &pgErr) &&
		pgErr.Code == "23505" &&
		pgErr.ConstraintName == "uq_task_image_subscription"
}
