package database

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestCreateInferenceTask(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "create-task-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)
	task := createInferenceTaskTestFixture(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	created, err := db.CreateInferenceTask(ctx, task)
	if err != nil {
		t.Fatalf("create inference task: %v", err)
	}

	if created.TaskID == "" {
		t.Error("expected generated task ID")
	}
	if created.Status != InferenceTaskStatusPending {
		t.Errorf("expected status %q, got %q", InferenceTaskStatusPending, created.Status)
	}
	if created.RetryCount != 0 {
		t.Errorf("expected retry count 0, got %d", created.RetryCount)
	}
	if created.CreatedAt.IsZero() {
		t.Error("expected created_at to be populated")
	}
	if created.SubmittedAt != nil {
		t.Error("expected submitted_at to be nil for a pending task")
	}
	if created.CompletedAt != nil {
		t.Error("expected completed_at to be nil for a pending task")
	}
	if created.ImageID != task.ImageID ||
		created.CameraSubscriptionID != task.CameraSubscriptionID ||
		created.ModelID != task.ModelID {
		t.Error("created task does not preserve supplied IDs")
	}
	if string(created.SubscriptionSnapshot) != string(task.SubscriptionSnapshot) {
		t.Error("created task does not preserve subscription snapshot")
	}
	if string(created.ModelSnapshot) != string(task.ModelSnapshot) {
		t.Error("created task does not preserve model snapshot")
	}
}

func TestGetInferenceTask(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	prefix := "get-task-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	fixture := createInferenceTaskTestFixture(t, db, prefix)

	createdAt := time.Now().Truncate(time.Microsecond)

	taskID := createTestTask(
		t,
		db,
		fixture.ImageID,
		fixture.CameraSubscriptionID,
		fixture.ModelID,
		fixture.SubscriptionSnapshot,
		fixture.ModelSnapshot,
		InferenceTaskStatusPending,
		createdAt,
		nil,
	)

	fixture.TaskID = taskID
	fixture.CreatedAt = createdAt

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	retrieved, err := db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get inference task: %v", err)
	}

	if retrieved.TaskID != fixture.TaskID {
		t.Errorf("expected task ID %q, got %q", fixture.TaskID, retrieved.TaskID)
	}
	if retrieved.ImageID != fixture.ImageID {
		t.Errorf("expected image ID %q, got %q", fixture.ImageID, retrieved.ImageID)
	}
	if retrieved.CameraSubscriptionID != fixture.CameraSubscriptionID {
		t.Errorf("expected camera subscription ID %q, got %q", fixture.CameraSubscriptionID, retrieved.CameraSubscriptionID)
	}
	if retrieved.ModelID != fixture.ModelID {
		t.Errorf("expected model ID %q, got %q", fixture.ModelID, retrieved.ModelID)
	}
	if retrieved.Status != InferenceTaskStatusPending {
		t.Errorf("expected status %q, got %q", InferenceTaskStatusPending, retrieved.Status)
	}
	if retrieved.RetryCount != 0 {
		t.Errorf("expected retry count 0, got %d", retrieved.RetryCount)
	}
	if !retrieved.CreatedAt.Equal(fixture.CreatedAt) {
		t.Errorf("expected created_at %v, got %v", fixture.CreatedAt, retrieved.CreatedAt)
	}
	if retrieved.SubmittedAt != nil {
		t.Error("expected submitted_at to be nil for a pending task")
	}
	if retrieved.CompletedAt != nil {
		t.Error("expected completed_at to be nil for a pending task")
	}
	assertJSONEqual(t, "subscription snapshot", retrieved.SubscriptionSnapshot, fixture.SubscriptionSnapshot)
	assertJSONEqual(t, "model snapshot", retrieved.ModelSnapshot, fixture.ModelSnapshot)
}

func TestGetInferenceTaskNotFound(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := db.GetInferenceTask(ctx, uuid.NewString())
	if err == nil {
		t.Fatal("expected error for nonexistent inference task")
	}

	if !isNoRowsError(err) {
		t.Errorf("expected wrapped no-rows error, got: %v", err)
	}
}

func TestUpdateInferenceTaskStatus(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	prefix := "update-task-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	fixture := createInferenceTaskTestFixture(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	createdAt := time.Now().Truncate(time.Microsecond)

	taskID := createTestTask(
		t,
		db,
		fixture.ImageID,
		fixture.CameraSubscriptionID,
		fixture.ModelID,
		fixture.SubscriptionSnapshot,
		fixture.ModelSnapshot,
		InferenceTaskStatusPending,
		createdAt,
		nil,
	)

	fixture.TaskID = taskID
	fixture.CreatedAt = createdAt

	tests := []struct {
		name             string
		status           string
		wantSubmittedAt  bool
		wantCompletedAt  bool
		repeatSubmission bool
	}{
		{
			name:             "submitted",
			status:           InferenceTaskStatusSubmitted,
			wantSubmittedAt:  true,
			repeatSubmission: true,
		},
		{
			name:            "completed",
			status:          InferenceTaskStatusCompleted,
			wantSubmittedAt: true,
			wantCompletedAt: true,
		},
		{
			name:            "failed",
			status:          InferenceTaskStatusFailed,
			wantSubmittedAt: true,
			wantCompletedAt: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := db.UpdateInferenceTaskStatus(ctx, taskID, tt.status); err != nil {
				t.Fatalf("update inference task status: %v", err)
			}

			updated, err := db.GetInferenceTask(ctx, taskID)
			if err != nil {
				t.Fatalf("get inference task: %v", err)
			}

			if updated.Status != tt.status {
				t.Errorf("expected status %q, got %q", tt.status, updated.Status)
			}

			if tt.repeatSubmission {
				if updated.SubmittedAt == nil {
					t.Fatal("expected submitted_at after successful submission")
				}

				firstSubmissionTime := *updated.SubmittedAt

				if err := db.UpdateInferenceTaskStatus(ctx, taskID, tt.status); err != nil {
					t.Fatalf("repeat inference task status update: %v", err)
				}

				updated, err = db.GetInferenceTask(ctx, taskID)
				if err != nil {
					t.Fatalf("get inference task after repeated update: %v", err)
				}

				if updated.SubmittedAt == nil {
					t.Fatal("expected submitted_at after repeated submission update")
				}

				if !updated.SubmittedAt.Equal(firstSubmissionTime) {
					t.Error("repeated submission update changed submitted_at")
				}
			}

			if tt.wantSubmittedAt && updated.SubmittedAt == nil {
				t.Error("expected submitted_at to be set")
			}

			if !tt.wantSubmittedAt && updated.SubmittedAt != nil {
				t.Error("expected submitted_at to be nil")
			}

			if tt.wantCompletedAt && updated.CompletedAt == nil {
				t.Error("expected completed_at to be set")
			}

			if !tt.wantCompletedAt && updated.CompletedAt != nil {
				t.Error("expected completed_at to be nil")
			}
		})
	}
}

func TestUpdateInferenceTaskStatusInvalid(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := db.UpdateInferenceTaskStatus(ctx, uuid.NewString(), "invalid")
	if err == nil {
		t.Fatal("expected error for invalid status")
	}
}

func TestUpdateInferenceTaskRetryCount(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "update-task-retry-count-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixture := createInferenceTaskTestFixture(t, db, prefix)

	createdAt := time.Now().Truncate(time.Microsecond)

	taskID := createTestTask(
		t,
		db,
		fixture.ImageID,
		fixture.CameraSubscriptionID,
		fixture.ModelID,
		fixture.SubscriptionSnapshot,
		fixture.ModelSnapshot,
		InferenceTaskStatusPending,
		createdAt,
		nil,
	)

	fixture.TaskID = taskID
	fixture.CreatedAt = createdAt
	// Record the retry count.
	if err := db.UpdateInferenceTaskRetryCount(ctx, taskID, 3); err != nil {
		t.Fatalf("update inference task retry count: %v", err)
	}

	task, err := db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get inference task: %v", err)
	}

	if task.RetryCount != 3 {
		t.Errorf("expected retry count 3, got %d", task.RetryCount)
	}

	// Verify that the count can be overwritten.
	if err := db.UpdateInferenceTaskRetryCount(ctx, taskID, 5); err != nil {
		t.Fatalf("update inference task retry count: %v", err)
	}

	task, err = db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get inference task: %v", err)
	}

	if task.RetryCount != 5 {
		t.Errorf("expected retry count 5, got %d", task.RetryCount)
	}

	// Negative retry counts must be rejected.
	if err := db.UpdateInferenceTaskRetryCount(ctx, taskID, -1); err == nil {
		t.Fatal("expected error for negative retry count")
	}

	// Verify that the existing count was not changed.
	task, err = db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get inference task: %v", err)
	}

	if task.RetryCount != 5 {
		t.Errorf("expected retry count to remain 5, got %d", task.RetryCount)
	}
}

func TestUpdateInferenceTaskStatusNotFound(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := db.UpdateInferenceTaskStatus(ctx, "00000000-0000-0000-0000-000000000000", InferenceTaskStatusSubmitted)
	if err == nil {
		t.Fatal("expected error when updating nonexistent inference task")
	}
}

func assertJSONEqual(t *testing.T, name string, got, want []byte) {
	t.Helper()

	var gotJSON, wantJSON any

	if err := json.Unmarshal(got, &gotJSON); err != nil {
		t.Fatalf("unmarshal retrieved %s: %v", name, err)
	}

	if err := json.Unmarshal(want, &wantJSON); err != nil {
		t.Fatalf("unmarshal expected %s: %v", name, err)
	}

	if !reflect.DeepEqual(gotJSON, wantJSON) {
		t.Errorf("%s does not match: got %s, want %s", name, got, want)
	}
}

func isNoRowsError(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
