package database

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestGetCameraSubscriptionDetailsByCameraID(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	ctx := context.Background()

	prefix := "camera-subscription-test-" + uuid.NewString() + "-"
	registerCameraSubscriptionTestCleanup(t, db, prefix)

	// Create cameras.
	cameraID := createCameraSubscriptionTestCamera(t, db, prefix+"camera")
	otherCameraID := createCameraSubscriptionTestCamera(t, db, prefix+"other-camera")

	// Create models.
	activeModelID := createCameraSubscriptionTestModel(
		t, db, prefix+"active-model", "active",
	)
	inactiveModelID := createCameraSubscriptionTestModel(
		t, db, prefix+"inactive-model", "inactive",
	)

	// Create subscriptions.
	subscriptionWithTaskID := createCameraSubscriptionTestSubscription(
		t, db, prefix+"subscription-with-task", activeModelID, "active", "2 minutes",
	)
	subscriptionWithoutTaskID := createCameraSubscriptionTestSubscription(
		t, db, prefix+"subscription-without-task", activeModelID, "active", "",
	)
	inactiveAssignmentSubscriptionID := createCameraSubscriptionTestSubscription(
		t, db, prefix+"inactive-assignment-subscription", activeModelID, "active", "",
	)
	inactiveSubscriptionID := createCameraSubscriptionTestSubscription(
		t, db, prefix+"inactive-subscription", activeModelID, "inactive", "",
	)
	inactiveModelSubscriptionID := createCameraSubscriptionTestSubscription(
		t, db, prefix+"inactive-model-subscription", inactiveModelID, "active", "",
	)

	// Create CameraSubscription assignments for the requested camera.
	assignmentWithTaskID := createCameraSubscriptionTestAssignment(
		t, db, cameraID, subscriptionWithTaskID, "active",
	)
	assignmentWithoutTaskID := createCameraSubscriptionTestAssignment(
		t, db, cameraID, subscriptionWithoutTaskID, "active",
	)
	createCameraSubscriptionTestAssignment(
		t, db, cameraID, inactiveAssignmentSubscriptionID, "inactive",
	)
	createCameraSubscriptionTestAssignment(
		t, db, cameraID, inactiveSubscriptionID, "active",
	)
	createCameraSubscriptionTestAssignment(
		t, db, cameraID, inactiveModelSubscriptionID, "active",
	)

	// Create an active assignment for a different camera.
	createCameraSubscriptionTestAssignment(
		t, db, otherCameraID, subscriptionWithTaskID, "active",
	)

	// Create two tasks for the first assignment.
	olderTaskCreatedAt := time.Date(
		2026, 12, 1, 12, 0, 0, 0, time.UTC,
	)
	latestTaskCreatedAt := olderTaskCreatedAt.Add(30 * time.Second)
	olderTaskSubmittedAt := olderTaskCreatedAt.Add(time.Second)

	createCameraSubscriptionTestTask(
		t,
		db,
		prefix,
		assignmentWithTaskID,
		activeModelID,
		"submitted",
		olderTaskCreatedAt,
		&olderTaskSubmittedAt,
	)

	// This pending task is newer but has not been submitted.
	// It must still be used as the latest task for scheduling.
	createCameraSubscriptionTestTask(
		t,
		db,
		prefix,
		assignmentWithTaskID,
		activeModelID,
		"pending",
		latestTaskCreatedAt,
		nil,
	)

	assignments, err := db.GetCameraSubscriptionDetailsByCameraID(ctx, cameraID)
	if err != nil {
		t.Fatalf("get camera subscription details: %v", err)
	}

	if len(assignments) != 2 {
		t.Fatalf("expected 2 active assignments, got %d", len(assignments))
	}

	// Index the results by CameraSubscription ID for easier assertions.
	assignmentsByID := make(map[string]CameraSubscriptionDetails)

	for _, assignment := range assignments {
		assignmentsByID[assignment.CameraSubscriptionID] = assignment
	}

	// Verify the assignment that has inference task history.
	withTask, ok := assignmentsByID[assignmentWithTaskID]
	if !ok {
		t.Fatal("expected assignment with task history in results")
	}

	if withTask.CameraID != cameraID {
		t.Errorf("expected camera ID %q, got %q", cameraID, withTask.CameraID)
	}

	if withTask.CameraName != prefix+"camera" {
		t.Errorf("expected camera name %q, got %q", prefix+"camera", withTask.CameraName)
	}

	if withTask.SubscriptionID != subscriptionWithTaskID {
		t.Errorf(
			"expected subscription ID %q, got %q",
			subscriptionWithTaskID,
			withTask.SubscriptionID,
		)
	}

	if withTask.SubscriptionName != prefix+"subscription-with-task" {
		t.Errorf(
			"expected subscription name %q, got %q",
			prefix+"subscription-with-task",
			withTask.SubscriptionName,
		)
	}

	var schedule map[string]string
	if err := json.Unmarshal(withTask.InferenceSchedule, &schedule); err != nil {
		t.Fatalf("unmarshal inference schedule: %v", err)
	}

	if schedule["type"] != "interval" || schedule["interval"] != "30s" {
		t.Errorf("unexpected inference schedule: %s", withTask.InferenceSchedule)
	}

	var savingPolicy map[string]bool
	if err := json.Unmarshal(withTask.SavingPolicy, &savingPolicy); err != nil {
		t.Fatalf("unmarshal saving policy: %v", err)
	}

	if !savingPolicy["save_images"] {
		t.Errorf("expected saving policy to enable save_images, got %s", withTask.SavingPolicy)
	}

	if withTask.MaxImageAge == nil {
		t.Fatal("expected max image age to be populated")
	}

	if *withTask.MaxImageAge != 2*time.Minute {
		t.Errorf("expected max image age 2m, got %s", *withTask.MaxImageAge)
	}

	if withTask.ModelID != activeModelID {
		t.Errorf("expected model ID %q, got %q", activeModelID, withTask.ModelID)
	}

	if withTask.ModelName != prefix+"active-model" {
		t.Errorf("expected model name %q, got %q", prefix+"active-model", withTask.ModelName)
	}

	if withTask.ModelReference != "reference-"+prefix+"active-model" {
		t.Errorf("unexpected model reference: %q", withTask.ModelReference)
	}

	if withTask.ModelType != "object-detection" {
		t.Errorf("expected model type %q, got %q", "object-detection", withTask.ModelType)
	}

	if withTask.ModelVersion != "1.0.0" {
		t.Errorf("expected model version %q, got %q", "1.0.0", withTask.ModelVersion)
	}

	if withTask.LastTaskCreatedAt == nil {
		t.Fatal("expected latest task creation time")
	}

	if !withTask.LastTaskCreatedAt.Equal(latestTaskCreatedAt) {
		t.Errorf(
			"expected latest task created at %s, got %s",
			latestTaskCreatedAt,
			*withTask.LastTaskCreatedAt,
		)
	}

	// Verify the assignment without task history.
	withoutTask, ok := assignmentsByID[assignmentWithoutTaskID]
	if !ok {
		t.Fatal("expected assignment without task history in results")
	}

	if withoutTask.LastTaskCreatedAt != nil {
		t.Errorf(
			"expected nil last task creation time, got %s",
			*withoutTask.LastTaskCreatedAt,
		)
	}

	if withoutTask.MaxImageAge != nil {
		t.Errorf("expected nil max image age, got %s", *withoutTask.MaxImageAge)
	}
}

func TestGetCameraSubscriptionDetailsByCameraIDNoAssignments(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	ctx := context.Background()

	prefix := "camera-subscription-empty-test-" + uuid.NewString() + "-"
	registerCameraSubscriptionTestCleanup(t, db, prefix)

	cameraID := createCameraSubscriptionTestCamera(t, db, prefix+"camera")

	assignments, err := db.GetCameraSubscriptionDetailsByCameraID(ctx, cameraID)
	if err != nil {
		t.Fatalf("get camera subscription details: %v", err)
	}

	if len(assignments) != 0 {
		t.Errorf("expected no assignments, got %d", len(assignments))
	}
}

// Test fixture helpers.

func createCameraSubscriptionTestCamera(
	t *testing.T,
	db *Database,
	name string,
) string {
	t.Helper()

	var cameraID string

	err := db.pool.QueryRow(context.Background(), `
		INSERT INTO cameras (
			camera_name,
			rtsp_url,
			status,
			acquisition_interval
		)
		VALUES ($1, $2, 'active', INTERVAL '5 seconds')
		RETURNING camera_id::text
	`,
		name,
		"rtsp://example.invalid/"+uuid.NewString(),
	).Scan(&cameraID)
	if err != nil {
		t.Fatalf("create test camera: %v", err)
	}

	return cameraID
}

func createCameraSubscriptionTestModel(
	t *testing.T,
	db *Database,
	name string,
	status string,
) string {
	t.Helper()

	var modelID string

	err := db.pool.QueryRow(context.Background(), `
		INSERT INTO models (
			model_name,
			model_reference,
			model_type,
			version,
			status
		)
		VALUES ($1, $2, 'object-detection', '1.0.0', $3)
		RETURNING model_id::text
	`,
		name,
		"reference-"+name,
		status,
	).Scan(&modelID)
	if err != nil {
		t.Fatalf("create test model: %v", err)
	}

	return modelID
}

func createCameraSubscriptionTestSubscription(
	t *testing.T,
	db *Database,
	name string,
	modelID string,
	status string,
	maxImageAge string,
) string {
	t.Helper()

	var subscriptionID string

	err := db.pool.QueryRow(context.Background(), `
		INSERT INTO subscriptions (
			subscription_name,
			model_id,
			inference_schedule,
			saving_policy,
			status,
			max_image_age
		)
		VALUES (
			$1,
			$2,
			'{"type":"interval","interval":"30s"}'::jsonb,
			'{"save_images":true}'::jsonb,
			$3,
			NULLIF($4, '')::interval
		)
		RETURNING subscription_id::text
	`,
		name,
		modelID,
		status,
		maxImageAge,
	).Scan(&subscriptionID)
	if err != nil {
		t.Fatalf("create test subscription: %v", err)
	}

	return subscriptionID
}

func createCameraSubscriptionTestAssignment(
	t *testing.T,
	db *Database,
	cameraID string,
	subscriptionID string,
	status string,
) string {
	t.Helper()

	var cameraSubscriptionID string

	err := db.pool.QueryRow(context.Background(), `
		INSERT INTO camera_subscriptions (
			camera_id,
			subscription_id,
			status
		)
		VALUES ($1, $2, $3)
		RETURNING camera_subscription_id::text
	`,
		cameraID,
		subscriptionID,
		status,
	).Scan(&cameraSubscriptionID)
	if err != nil {
		t.Fatalf("create test camera subscription: %v", err)
	}

	return cameraSubscriptionID
}

func createCameraSubscriptionTestTask(
	t *testing.T,
	db *Database,
	prefix string,
	cameraSubscriptionID string,
	modelID string,
	status string,
	createdAt time.Time,
	submittedAt *time.Time,
) {
	t.Helper()

	ctx := context.Background()

	var imageID string

	err := db.pool.QueryRow(ctx, `
		INSERT INTO images (
			image_reference,
			camera_id,
			camera_snapshot,
			captured_at
		)
		SELECT
			$1,
			camera_id,
			'{}'::jsonb,
			$2
		FROM camera_subscriptions
		WHERE camera_subscription_id = $3
		RETURNING image_id::text
	`,
		prefix+uuid.NewString()+".png",
		createdAt,
		cameraSubscriptionID,
	).Scan(&imageID)
	if err != nil {
		t.Fatalf("create test image: %v", err)
	}

	var submittedAtValue any
	if submittedAt != nil {
		submittedAtValue = *submittedAt
	}

	_, err = db.pool.Exec(ctx, `
		INSERT INTO inference_tasks (
			image_id,
			camera_subscription_id,
			model_id,
			subscription_snapshot,
			model_snapshot,
			status,
			created_at,
			submitted_at
		)
		VALUES ($1, $2, $3, '{}'::jsonb, '{}'::jsonb, $4, $5, $6)
	`,
		imageID,
		cameraSubscriptionID,
		modelID,
		status,
		createdAt,
		submittedAtValue,
	)
	if err != nil {
		t.Fatalf("create test inference task: %v", err)
	}
}

func registerCameraSubscriptionTestCleanup(
	t *testing.T,
	db *Database,
	prefix string,
) {
	t.Helper()

	t.Cleanup(func() {
		ctx := context.Background()
		pattern := prefix + "%"

		queries := []string{
			`
				DELETE FROM inference_tasks
				WHERE camera_subscription_id IN (
					SELECT cs.camera_subscription_id
					FROM camera_subscriptions cs
					JOIN cameras c ON c.camera_id = cs.camera_id
					WHERE c.camera_name LIKE $1
				)
			`,
			`
				DELETE FROM images
				WHERE camera_id IN (
					SELECT camera_id
					FROM cameras
					WHERE camera_name LIKE $1
				)
			`,
			`
				DELETE FROM camera_subscriptions
				WHERE camera_id IN (
					SELECT camera_id
					FROM cameras
					WHERE camera_name LIKE $1
				)
			`,
			`
				DELETE FROM subscriptions
				WHERE subscription_name LIKE $1
			`,
			`
				DELETE FROM models
				WHERE model_name LIKE $1
			`,
			`
				DELETE FROM cameras
				WHERE camera_name LIKE $1
			`,
		}

		for _, query := range queries {
			if _, err := db.pool.Exec(ctx, query, pattern); err != nil {
				t.Errorf("clean up camera subscription test data: %v", err)
				return
			}
		}
	})
}
