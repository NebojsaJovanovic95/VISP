package database

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func newInferenceTaskTestDB(t *testing.T) *Database {
	t.Helper()

	if os.Getenv("POSTGRES_PASSWORD") == "" {
		t.Skip("PostgreSQL environment variables are not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}

	db, err := New(ctx, cfg.Database)
	if err != nil {
		t.Fatalf("connect to database: %v", err)
	}

	t.Cleanup(db.Close)

	return db
}

// createInferenceTaskTestFixture creates the records required to create an inference task.
func createInferenceTaskTestFixture(t *testing.T, db *Database) InferenceTask {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	suffix := uuid.NewString()

	var cameraID, modelID, subscriptionID string
	var cameraSubscriptionID, imageID string

	err := db.pool.QueryRow(ctx, `
		INSERT INTO cameras (
			camera_name, rtsp_url, status, acquisition_interval
		)
		VALUES ($1, 'rtsp://localhost/test', 'active', '5 seconds')
		RETURNING camera_id::text
	`, "Test Camera "+suffix).Scan(&cameraID)
	if err != nil {
		t.Fatalf("create camera: %v", err)
	}

	err = db.pool.QueryRow(ctx, `
		INSERT INTO models (
			model_name, model_reference, model_type, version, status
		)
		VALUES ($1, $2, 'object_detection', '1.0', 'active')
		RETURNING model_id::text
	`, "Test Model "+suffix, "test-model-"+suffix).Scan(&modelID)
	if err != nil {
		t.Fatalf("create model: %v", err)
	}

	err = db.pool.QueryRow(ctx, `
		INSERT INTO subscriptions (
			subscription_name, model_id, inference_schedule, saving_policy, status
		)
		VALUES ($1, $2, '{}', '{}', 'active')
		RETURNING subscription_id::text
	`, "Test Subscription "+suffix, modelID).Scan(&subscriptionID)
	if err != nil {
		t.Fatalf("create subscription: %v", err)
	}

	err = db.pool.QueryRow(ctx, `
		INSERT INTO camera_subscriptions (camera_id, subscription_id, status)
		VALUES ($1, $2, 'active')
		RETURNING camera_subscription_id::text
	`, cameraID, subscriptionID).Scan(&cameraSubscriptionID)
	if err != nil {
		t.Fatalf("create camera subscription: %v", err)
	}

	err = db.pool.QueryRow(ctx, `
		INSERT INTO images (
			image_reference, camera_id, camera_snapshot, captured_at
		)
		VALUES ($1, $2, '{}', NOW())
		RETURNING image_id::text
	`, "test/"+suffix+".png", cameraID).Scan(&imageID)
	if err != nil {
		t.Fatalf("create image: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()

		_, err := db.pool.Exec(cleanupCtx, `
			DELETE FROM images WHERE image_id = $1
		`, imageID)
		if err != nil {
			t.Errorf("delete test image: %v", err)
		}

		_, err = db.pool.Exec(cleanupCtx, `
			DELETE FROM camera_subscriptions WHERE camera_subscription_id = $1
		`, cameraSubscriptionID)
		if err != nil {
			t.Errorf("delete test camera subscription: %v", err)
		}

		_, err = db.pool.Exec(cleanupCtx, `
			DELETE FROM subscriptions WHERE subscription_id = $1
		`, subscriptionID)
		if err != nil {
			t.Errorf("delete test subscription: %v", err)
		}

		_, err = db.pool.Exec(cleanupCtx, `
			DELETE FROM models WHERE model_id = $1
		`, modelID)
		if err != nil {
			t.Errorf("delete test model: %v", err)
		}

		_, err = db.pool.Exec(cleanupCtx, `
			DELETE FROM cameras WHERE camera_id = $1
		`, cameraID)
		if err != nil {
			t.Errorf("delete test camera: %v", err)
		}
	})

	return InferenceTask{
		ImageID:              imageID,
		CameraSubscriptionID: cameraSubscriptionID,
		ModelID:              modelID,
		SubscriptionSnapshot: []byte(`{"subscription_name":"Test Subscription"}`),
		ModelSnapshot:        []byte(`{"model_name":"Test Model"}`),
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

func TestCreateInferenceTask(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	task := createInferenceTaskTestFixture(t, db)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	created, err := db.CreateInferenceTask(ctx, task)
	if err != nil {
		t.Fatalf("create inference task: %v", err)
	}

	t.Cleanup(func() {
		_, err := db.pool.Exec(context.Background(),
			`DELETE FROM inference_tasks WHERE task_id = $1`, created.TaskID)
		if err != nil {
			t.Errorf("delete test inference task: %v", err)
		}
	})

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
	task := createInferenceTaskTestFixture(t, db)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	created, err := db.CreateInferenceTask(ctx, task)
	if err != nil {
		t.Fatalf("create inference task: %v", err)
	}

	t.Cleanup(func() {
		_, err := db.pool.Exec(context.Background(),
			`DELETE FROM inference_tasks WHERE task_id = $1`, created.TaskID)
		if err != nil {
			t.Errorf("delete test inference task: %v", err)
		}
	})

	retrieved, err := db.GetInferenceTask(ctx, created.TaskID)
	if err != nil {
		t.Fatalf("get inference task: %v", err)
	}

	if retrieved.TaskID != created.TaskID {
		t.Errorf("expected task ID %q, got %q", created.TaskID, retrieved.TaskID)
	}
	if retrieved.ImageID != task.ImageID {
		t.Errorf("expected image ID %q, got %q", task.ImageID, retrieved.ImageID)
	}
	if retrieved.CameraSubscriptionID != task.CameraSubscriptionID {
		t.Errorf("expected camera subscription ID %q, got %q", task.CameraSubscriptionID, retrieved.CameraSubscriptionID)
	}
	if retrieved.ModelID != task.ModelID {
		t.Errorf("expected model ID %q, got %q", task.ModelID, retrieved.ModelID)
	}
	if retrieved.Status != InferenceTaskStatusPending {
		t.Errorf("expected status %q, got %q", InferenceTaskStatusPending, retrieved.Status)
	}
	if retrieved.RetryCount != 0 {
		t.Errorf("expected retry count 0, got %d", retrieved.RetryCount)
	}
	if !retrieved.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("expected created_at %v, got %v", created.CreatedAt, retrieved.CreatedAt)
	}
	if retrieved.SubmittedAt != nil {
		t.Error("expected submitted_at to be nil for a pending task")
	}
	if retrieved.CompletedAt != nil {
		t.Error("expected completed_at to be nil for a pending task")
	}
	assertJSONEqual(t, "subscription snapshot", retrieved.SubscriptionSnapshot, task.SubscriptionSnapshot)
	assertJSONEqual(t, "model snapshot", retrieved.ModelSnapshot, task.ModelSnapshot)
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

func isNoRowsError(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

func TestUpdateInferenceTaskStatus(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixture := createInferenceTaskTestFixture(t, db)

	created, err := db.CreateInferenceTask(ctx, fixture)
	if err != nil {
		t.Fatalf("create inference task: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()

		_, err := db.pool.Exec(cleanupCtx, `
			DELETE FROM inference_tasks WHERE task_id = $1
		`, created.TaskID)
		if err != nil {
			t.Errorf("delete inference task: %v", err)
		}
	})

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
			if err := db.UpdateInferenceTaskStatus(ctx, created.TaskID, tt.status); err != nil {
				t.Fatalf("update inference task status: %v", err)
			}

			updated, err := db.GetInferenceTask(ctx, created.TaskID)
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

				if err := db.UpdateInferenceTaskStatus(ctx, created.TaskID, tt.status); err != nil {
					t.Fatalf("repeat inference task status update: %v", err)
				}

				updated, err = db.GetInferenceTask(ctx, created.TaskID)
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

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixture := createInferenceTaskTestFixture(t, db)

	created, err := db.CreateInferenceTask(ctx, fixture)
	if err != nil {
		t.Fatalf("create inference task: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()

		_, err := db.pool.Exec(cleanupCtx, `
			DELETE FROM inference_tasks WHERE task_id = $1
		`, created.TaskID)
		if err != nil {
			t.Errorf("delete inference task: %v", err)
		}
	})

	// Record the retry count.
	if err := db.UpdateInferenceTaskRetryCount(ctx, created.TaskID, 3); err != nil {
		t.Fatalf("update inference task retry count: %v", err)
	}

	task, err := db.GetInferenceTask(ctx, created.TaskID)
	if err != nil {
		t.Fatalf("get inference task: %v", err)
	}

	if task.RetryCount != 3 {
		t.Errorf("expected retry count 3, got %d", task.RetryCount)
	}

	// Verify that the count can be overwritten.
	if err := db.UpdateInferenceTaskRetryCount(ctx, created.TaskID, 5); err != nil {
		t.Fatalf("update inference task retry count: %v", err)
	}

	task, err = db.GetInferenceTask(ctx, created.TaskID)
	if err != nil {
		t.Fatalf("get inference task: %v", err)
	}

	if task.RetryCount != 5 {
		t.Errorf("expected retry count 5, got %d", task.RetryCount)
	}

	// Negative retry counts must be rejected.
	if err := db.UpdateInferenceTaskRetryCount(ctx, created.TaskID, -1); err == nil {
		t.Fatal("expected error for negative retry count")
	}

	// Verify that the existing count was not changed.
	task, err = db.GetInferenceTask(ctx, created.TaskID)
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
