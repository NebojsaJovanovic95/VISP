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
	registerTestCleanup(t, db, prefix)

	// Create cameras.
	cameraID := createTestCamera(t, db, prefix+"camera")
	otherCameraID := createTestCamera(t, db, prefix+"other-camera")

	// Create models.
	activeModelID := createTestModel(
		t, db, prefix+"active-model", "active",
	)
	inactiveModelID := createTestModel(
		t, db, prefix+"inactive-model", "inactive",
	)

	// Create subscriptions.
	subscriptionWithTaskID := createTestSubscription(
		t, db, prefix+"subscription-with-task", activeModelID, "active", "2 minutes",
	)
	subscriptionWithoutTaskID := createTestSubscription(
		t, db, prefix+"subscription-without-task", activeModelID, "active", "",
	)
	inactiveAssignmentSubscriptionID := createTestSubscription(
		t, db, prefix+"inactive-assignment-subscription", activeModelID, "active", "",
	)
	inactiveSubscriptionID := createTestSubscription(
		t, db, prefix+"inactive-subscription", activeModelID, "inactive", "",
	)
	inactiveModelSubscriptionID := createTestSubscription(
		t, db, prefix+"inactive-model-subscription", inactiveModelID, "active", "",
	)

	// Create CameraSubscription assignments for the requested camera.
	assignmentWithTaskID := createTestCameraSubscription(
		t, db, cameraID, subscriptionWithTaskID, "active",
	)
	assignmentWithoutTaskID := createTestCameraSubscription(
		t, db, cameraID, subscriptionWithoutTaskID, "active",
	)
	createTestCameraSubscription(
		t, db, cameraID, inactiveAssignmentSubscriptionID, "inactive",
	)
	createTestCameraSubscription(
		t, db, cameraID, inactiveSubscriptionID, "active",
	)
	createTestCameraSubscription(
		t, db, cameraID, inactiveModelSubscriptionID, "active",
	)

	// Create an active assignment for a different camera.
	createTestCameraSubscription(
		t, db, otherCameraID, subscriptionWithTaskID, "active",
	)

	// Create two tasks for the first assignment.
	olderTaskCreatedAt := time.Date(
		2026, 12, 1, 12, 0, 0, 0, time.UTC,
	)
	latestTaskCreatedAt := olderTaskCreatedAt.Add(30 * time.Second)
	olderTaskSubmittedAt := olderTaskCreatedAt.Add(time.Second)

	olderImageID := createTestImage(
		t, db, prefix, cameraID, olderTaskCreatedAt,
	)

	latestImageID := createTestImage(
		t, db, prefix, cameraID, latestTaskCreatedAt,
	)
	createTestTask(
		t,
		db,
		olderImageID,
		assignmentWithTaskID,
		activeModelID,
		[]byte(`{}`),
		[]byte(`{}`),
		"submitted",
		olderTaskCreatedAt,
		&olderTaskSubmittedAt,
	)

	// This pending task is newer but has not been submitted.
	// It must still be used as the latest task for scheduling.
	createTestTask(
		t,
		db,
		latestImageID,
		assignmentWithTaskID,
		activeModelID,
		[]byte(`{}`),
		[]byte(`{}`),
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
	registerTestCleanup(t, db, prefix)

	cameraID := createTestCamera(t, db, prefix+"camera")

	assignments, err := db.GetCameraSubscriptionDetailsByCameraID(ctx, cameraID)
	if err != nil {
		t.Fatalf("get camera subscription details: %v", err)
	}

	if len(assignments) != 0 {
		t.Errorf("expected no assignments, got %d", len(assignments))
	}
}
