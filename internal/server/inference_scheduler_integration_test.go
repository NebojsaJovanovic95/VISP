package server

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/database"
	"github.com/google/uuid"
)

func TestScheduleInferenceForCamera(t *testing.T) {
	server, pool := newIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	prefix := "scheduler-integration-" + uuid.NewString() + "-"
	registerTestCleanup(t, pool, prefix)

	cameraID := createTestCamera(t, ctx, pool, prefix+"camera")
	modelID := createTestModel(t, ctx, pool, prefix+"model")

	// Create assignments with different scheduling conditions.
	firstTask := createTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "first-task", "15 minutes",
	)
	notDue := createTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "not-due", "15 minutes",
	)
	due := createTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "due", "15 minutes",
	)
	staleImage := createTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "stale-image", "5 minutes",
	)
	unrestrictedAge := createTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "unrestricted-age", "",
	)
	duplicate := createTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "duplicate", "15 minutes",
	)

	now := time.Now().UTC()

	// The latest image is ten minutes old.
	// It is eligible for the 15-minute assignments but not the 5-minute one.
	latestImageID := createTestImage(
		t, ctx, pool, cameraID, now.Add(-10*time.Minute),
	)

	// Older image used by assignments that already have task history.
	olderImageID := createTestImage(
		t, ctx, pool, cameraID, now.Add(-time.Hour),
	)

	// This assignment has a task, but its 30-second interval has not elapsed.
	createTestInferenceTask(
		t, ctx, pool, notDue, olderImageID, now.Add(-10*time.Second),
	)

	// This assignment has a task whose interval has elapsed.
	createTestInferenceTask(
		t, ctx, pool, due, olderImageID, now.Add(-time.Minute),
	)

	// This assignment already has a task for the latest image.
	// Its interval has elapsed, but the unique constraint must prevent a duplicate.
	createTestInferenceTask(
		t, ctx, pool, duplicate, latestImageID, now.Add(-time.Minute),
	)

	tasks, err := server.scheduleInferenceForCamera(ctx, cameraID)
	if err != nil {
		t.Fatalf("schedule inference for camera: %v", err)
	}

	// Expected new tasks:
	// - firstTask: no previous task
	// - due: previous task interval elapsed
	// - unrestrictedAge: nil max_image_age
	if len(tasks) != 3 {
		t.Fatalf("expected 3 new inference tasks, got %d", len(tasks))
	}

	createdByAssignment := make(map[string]database.InferenceTask)

	for _, task := range tasks {
		createdByAssignment[task.CameraSubscriptionID] = task

		if task.ImageID != latestImageID {
			t.Errorf(
				"expected task to use latest image %q, got %q",
				latestImageID,
				task.ImageID,
			)
		}

		if task.Status != database.InferenceTaskStatusPending {
			t.Errorf(
				"expected task status %q, got %q",
				database.InferenceTaskStatusPending,
				task.Status,
			)
		}
	}

	expectedCreatedAssignments := []testAssignment{
		firstTask,
		due,
		unrestrictedAge,
	}

	for _, assignment := range expectedCreatedAssignments {
		task, ok := createdByAssignment[assignment.CameraSubscriptionID]
		if !ok {
			t.Errorf(
				"expected task for CameraSubscription %s",
				assignment.CameraSubscriptionID,
			)
			continue
		}

		if task.TaskID == "" {
			t.Errorf(
				"expected generated task ID for CameraSubscription %s",
				assignment.CameraSubscriptionID,
			)
		}

		// Verify the Subscription snapshot.
		var subscriptionSnapshot map[string]any
		if err := json.Unmarshal(task.SubscriptionSnapshot, &subscriptionSnapshot); err != nil {
			t.Fatalf("decode subscription snapshot: %v", err)
		}

		if subscriptionSnapshot["subscription_id"] != assignment.SubscriptionID {
			t.Errorf(
				"expected subscription snapshot ID %q, got %v",
				assignment.SubscriptionID,
				subscriptionSnapshot["subscription_id"],
			)
		}

		// Verify the Model snapshot.
		var modelSnapshot map[string]any
		if err := json.Unmarshal(task.ModelSnapshot, &modelSnapshot); err != nil {
			t.Fatalf("decode model snapshot: %v", err)
		}

		if modelSnapshot["model_id"] != assignment.ModelID {
			t.Errorf(
				"expected model snapshot ID %q, got %v",
				assignment.ModelID,
				modelSnapshot["model_id"],
			)
		}
	}

	// Verify assignments that must not receive a new task.
	expectedUnchangedAssignments := []testAssignment{
		notDue,
		staleImage,
		duplicate,
	}

	for _, assignment := range expectedUnchangedAssignments {
		if _, ok := createdByAssignment[assignment.CameraSubscriptionID]; ok {
			t.Errorf(
				"did not expect a new task for CameraSubscription %s",
				assignment.CameraSubscriptionID,
			)
		}
	}

	// Verify the actual task counts persisted in PostgreSQL.
	expectedTaskCounts := []struct {
		assignment testAssignment
		count      int
	}{
		{firstTask, 1},
		{notDue, 1},
		{due, 2},
		{staleImage, 0},
		{unrestrictedAge, 1},
		{duplicate, 1},
	}

	for _, expected := range expectedTaskCounts {
		var count int

		err := pool.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM inference_tasks
			WHERE camera_subscription_id = $1
		`, expected.assignment.CameraSubscriptionID).Scan(&count)
		if err != nil {
			t.Fatalf("count inference tasks: %v", err)
		}

		if count != expected.count {
			t.Errorf(
				"CameraSubscription %s: expected %d tasks, got %d",
				expected.assignment.CameraSubscriptionID,
				expected.count,
				count,
			)
		}
	}
}

func TestScheduleInferenceForCameraWithoutAvailableImage(t *testing.T) {
	server, pool := newIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	prefix := "scheduler-no-image-" + uuid.NewString() + "-"
	registerTestCleanup(t, pool, prefix)

	cameraID := createTestCamera(t, ctx, pool, prefix+"camera")
	modelID := createTestModel(t, ctx, pool, prefix+"model")

	createTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "assignment", "",
	)

	tasks, err := server.scheduleInferenceForCamera(ctx, cameraID)
	if err != nil {
		t.Fatalf("schedule inference without available image: %v", err)
	}

	if len(tasks) != 0 {
		t.Errorf("expected no inference tasks, got %d", len(tasks))
	}
}
