package server

import (
	"context"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/database"
	"github.com/NebojsaJovanovic95/VISP/internal/messaging"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestValidateInferenceResult(t *testing.T) {
	tests := []struct {
		name          string
		taskID        string
		correlationID string
		wantErr       bool
	}{
		{
			name:          "matching task and correlation IDs",
			taskID:        "task-123",
			correlationID: "task-123",
		},
		{
			name:          "missing task ID",
			taskID:        "",
			correlationID: "task-123",
			wantErr:       true,
		},
		{
			name:          "missing correlation ID",
			taskID:        "task-123",
			correlationID: "",
			wantErr:       true,
		},
		{
			name:          "mismatched task and correlation IDs",
			taskID:        "task-123",
			correlationID: "task-456",
			wantErr:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := messaging.InferenceResult{TaskID: tt.taskID}
			err := validateInferenceResult(result, tt.correlationID)

			if (err != nil) != tt.wantErr {
				t.Fatalf("validateInferenceResult() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestPersistInferenceResult(t *testing.T) {
	server, pool, ctx, taskID := newInferenceResultPersistenceFixture(t)

	completedAt := time.Now().UTC().Truncate(time.Microsecond)

	result := messaging.InferenceResult{
		TaskID:             taskID,
		Status:             database.InferenceTaskStatusCompleted,
		CompletedAt:        completedAt,
		ProcessingDuration: 1250 * time.Millisecond,
		Detections: []messaging.Detection{
			{
				ClassID:    0,
				ClassName:  "person",
				Confidence: 0.95,
				XMin:       0.1,
				YMin:       0.2,
				Width:      0.3,
				Height:     0.4,
			},
			{
				ClassID:    2,
				ClassName:  "vehicle",
				Confidence: 0.87,
				XMin:       0.5,
				YMin:       0.1,
				Width:      0.2,
				Height:     0.3,
			},
		},
	}

	if err := server.persistInferenceResult(ctx, result); err != nil {
		t.Fatalf("persist inference result: %v", err)
	}

	var (
		resultID       string
		status         string
		storedAt       time.Time
		detectionCount int
	)

	err := pool.QueryRow(ctx, `
		SELECT
			result_id::text,
			status,
			completed_at,
			detection_count
		FROM inference_results
		WHERE task_id = $1
	`, taskID).Scan(
		&resultID,
		&status,
		&storedAt,
		&detectionCount,
	)
	if err != nil {
		t.Fatalf("get persisted inference result: %v", err)
	}

	if status != database.InferenceTaskStatusCompleted {
		t.Errorf("expected result status completed, got %q", status)
	}

	if !storedAt.Equal(completedAt) {
		t.Errorf("expected completed_at %v, got %v", completedAt, storedAt)
	}

	if detectionCount != 2 {
		t.Errorf("expected detection count 2, got %d", detectionCount)
	}

	var storedDetections int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM detections
		WHERE result_id = $1
	`, resultID).Scan(&storedDetections)
	if err != nil {
		t.Fatalf("count persisted detections: %v", err)
	}

	if storedDetections != 2 {
		t.Errorf("expected 2 persisted detections, got %d", storedDetections)
	}

	var (
		classID    int
		className  string
		confidence float64
		xMin       float64
		yMin       float64
		width      float64
		height     float64
	)

	err = pool.QueryRow(ctx, `
		SELECT
			class_id,
			class_name,
			confidence,
			x_min,
			y_min,
			width,
			height
		FROM detections
		WHERE result_id = $1
		ORDER BY class_id
		LIMIT 1
	`, resultID).Scan(
		&classID,
		&className,
		&confidence,
		&xMin,
		&yMin,
		&width,
		&height,
	)
	if err != nil {
		t.Fatalf("get persisted detection: %v", err)
	}

	if classID != 0 || className != "person" {
		t.Errorf("unexpected detection class: id=%d name=%q", classID, className)
	}

	if confidence != 0.95 || xMin != 0.1 || yMin != 0.2 || width != 0.3 || height != 0.4 {
		t.Errorf(
			"unexpected detection values: confidence=%v bbox=(%v, %v, %v, %v)",
			confidence, xMin, yMin, width, height,
		)
	}

	task, err := server.db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get completed inference task: %v", err)
	}

	if task.Status != database.InferenceTaskStatusCompleted {
		t.Errorf("expected task status completed, got %q", task.Status)
	}

	if task.RetryCount != 0 {
		t.Errorf("expected retry count 0, got %d", task.RetryCount)
	}

	if task.CompletedAt == nil {
		t.Error("expected task completed_at to be set")
	}
}

func TestPersistInferenceResultWithoutDetections(t *testing.T) {
	server, pool, ctx, taskID := newInferenceResultPersistenceFixture(t)

	result := messaging.InferenceResult{
		TaskID:             taskID,
		Status:             database.InferenceTaskStatusCompleted,
		CompletedAt:        time.Now().UTC(),
		ProcessingDuration: 500 * time.Millisecond,
		Detections:         []messaging.Detection{},
	}

	if err := server.persistInferenceResult(ctx, result); err != nil {
		t.Fatalf("persist inference result without detections: %v", err)
	}

	var detectionCount int

	err := pool.QueryRow(ctx, `
		SELECT detection_count
		FROM inference_results
		WHERE task_id = $1
	`, taskID).Scan(&detectionCount)
	if err != nil {
		t.Fatalf("get inference result detection count: %v", err)
	}

	if detectionCount != 0 {
		t.Errorf("expected detection count 0, got %d", detectionCount)
	}

	var storedDetections int

	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM detections d
		JOIN inference_results ir ON ir.result_id = d.result_id
		WHERE ir.task_id = $1
	`, taskID).Scan(&storedDetections)
	if err != nil {
		t.Fatalf("count persisted detections: %v", err)
	}

	if storedDetections != 0 {
		t.Errorf("expected no detection records, got %d", storedDetections)
	}

	task, err := server.db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get completed inference task: %v", err)
	}

	if task.Status != database.InferenceTaskStatusCompleted {
		t.Errorf("expected task status completed, got %q", task.Status)
	}
}

func TestPersistInferenceResultUnsupportedStatus(t *testing.T) {
	server, pool, ctx, taskID := newInferenceResultPersistenceFixture(t)

	result := messaging.InferenceResult{
		TaskID:      taskID,
		Status:      database.InferenceTaskStatusFailed,
		CompletedAt: time.Now().UTC(),
	}

	err := server.persistInferenceResult(ctx, result)
	if err == nil {
		t.Fatal("expected error for unsupported inference result status")
	}

	task, err := server.db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get inference task: %v", err)
	}

	if task.Status != database.InferenceTaskStatusSubmitted {
		t.Errorf("expected task status submitted, got %q", task.Status)
	}

	var resultCount int

	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM inference_results
		WHERE task_id = $1
	`, taskID).Scan(&resultCount)
	if err != nil {
		t.Fatalf("count inference results: %v", err)
	}

	if resultCount != 0 {
		t.Errorf("expected no persisted results, got %d", resultCount)
	}
}

func TestPersistInferenceResultDatabaseFailure(t *testing.T) {
	server, _, ctx, taskID := newInferenceResultPersistenceFixture(t)

	result := messaging.InferenceResult{
		TaskID:      taskID,
		Status:      database.InferenceTaskStatusCompleted,
		CompletedAt: time.Now().UTC(),
	}

	cancelledCtx, cancel := context.WithCancel(ctx)
	cancel()

	err := server.persistInferenceResult(cancelledCtx, result)
	if err == nil {
		t.Fatal("expected error when database operation uses a cancelled context")
	}

	task, err := server.db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get inference task after failed persistence: %v", err)
	}

	if task.Status != database.InferenceTaskStatusSubmitted {
		t.Errorf("expected task status submitted after failed persistence, got %q", task.Status)
	}
}

func TestMarkInferenceTaskFailed(t *testing.T) {
	server, _, ctx, taskID := newInferenceResultPersistenceFixture(t)

	if err := server.db.UpdateInferenceTaskStatus(
		ctx,
		taskID,
		database.InferenceTaskStatusFailed,
	); err != nil {
		t.Fatalf("mark inference task as failed: %v", err)
	}

	task, err := server.db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get failed inference task: %v", err)
	}

	if task.Status != database.InferenceTaskStatusFailed {
		t.Errorf("expected task status failed, got %q", task.Status)
	}

	if task.CompletedAt == nil {
		t.Error("expected task completed_at to be set")
	}

	if task.RetryCount != 0 {
		t.Errorf("expected retry count 0, got %d", task.RetryCount)
	}
}

// newInferenceResultPersistenceFixture creates a submitted task for persistence tests.
func newInferenceResultPersistenceFixture(t *testing.T) (*Server, *pgxpool.Pool, context.Context, string) {
	t.Helper()

	server, pool := newSchedulerIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)

	prefix := "inference-result-" + uuid.NewString() + "-"

	registerSchedulerIntegrationCleanup(t, pool, prefix)
	registerInferenceResultCleanup(t, pool, prefix)

	cameraID := createSchedulerTestCamera(t, ctx, pool, prefix+"camera")
	modelID := createSchedulerTestModel(t, ctx, pool, prefix+"model")

	assignment := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "assignment", "",
	)

	imageID := createSchedulerTestImage(
		t, ctx, pool, cameraID, time.Now().UTC(),
	)

	taskID := createSchedulerTestTask(
		t, ctx, pool, assignment, imageID, time.Now().UTC(),
	)

	_, err := pool.Exec(ctx, `
		UPDATE inference_tasks
		SET status = $2, submitted_at = NOW()
		WHERE task_id = $1
	`, taskID, database.InferenceTaskStatusSubmitted)
	if err != nil {
		t.Fatalf("mark inference task as submitted: %v", err)
	}

	return server, pool, ctx, taskID
}

// registerInferenceResultCleanup removes result records before the shared
// scheduler cleanup removes their referenced inference tasks.
func registerInferenceResultCleanup(t *testing.T, pool *pgxpool.Pool, prefix string) {
	t.Helper()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		_, err := pool.Exec(ctx, `
			DELETE FROM detections
			WHERE result_id IN (
				SELECT ir.result_id
				FROM inference_results ir
				JOIN inference_tasks it ON it.task_id = ir.task_id
				JOIN camera_subscriptions cs
					ON cs.camera_subscription_id = it.camera_subscription_id
				JOIN cameras c ON c.camera_id = cs.camera_id
				WHERE c.camera_name LIKE $1
			)
		`, prefix+"%")
		if err != nil {
			t.Errorf("clean up inference result detections: %v", err)
			return
		}

		_, err = pool.Exec(ctx, `
			DELETE FROM inference_results
			WHERE task_id IN (
				SELECT it.task_id
				FROM inference_tasks it
				JOIN camera_subscriptions cs
					ON cs.camera_subscription_id = it.camera_subscription_id
				JOIN cameras c ON c.camera_id = cs.camera_id
				WHERE c.camera_name LIKE $1
			)
		`, prefix+"%")
		if err != nil {
			t.Errorf("clean up inference results: %v", err)
		}
	})
}
