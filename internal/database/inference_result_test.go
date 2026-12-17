package database

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCreateInferenceResult(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "create-result-test-" + uuid.NewString()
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

	result := InferenceResult{
		TaskID:             taskID,
		Status:             "success",
		CompletedAt:        time.Now().UTC().Truncate(time.Microsecond),
		ProcessingDuration: 420 * time.Millisecond,
		ResultMetadata:     []byte(`{"engine_version":"1.0"}`),
	}

	detections := []Detection{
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
			ClassID:    1,
			ClassName:  "helmet",
			Confidence: 0.87,
			XMin:       0.5,
			YMin:       0.2,
			Width:      0.2,
			Height:     0.3,
		},
	}

	created, err := db.CreateInferenceResult(ctx, result, detections)
	if err != nil {
		t.Fatalf("create inference result: %v", err)
	}

	if created.ResultID == "" {
		t.Fatal("expected generated result ID")
	}

	if created.DetectionCount != len(detections) {
		t.Errorf("expected detection count %d, got %d", len(detections), created.DetectionCount)
	}

	var (
		status             string
		completedAt        time.Time
		processingDuration int64
		detectionCount     int
		resultMetadata     []byte
	)

	err = db.pool.QueryRow(ctx, `
		SELECT
			status,
			completed_at,
			(EXTRACT(EPOCH FROM processing_duration) * 1000000)::bigint,
			detection_count,
			result_metadata
		FROM inference_results
		WHERE result_id = $1
	`, created.ResultID).Scan(
		&status,
		&completedAt,
		&processingDuration,
		&detectionCount,
		&resultMetadata,
	)
	if err != nil {
		t.Fatalf("get persisted inference result: %v", err)
	}

	if status != result.Status {
		t.Errorf("expected status %q, got %q", result.Status, status)
	}

	if !completedAt.Equal(result.CompletedAt) {
		t.Errorf("expected completed_at %v, got %v", result.CompletedAt, completedAt)
	}

	if processingDuration != result.ProcessingDuration.Microseconds() {
		t.Errorf("expected processing duration %d microseconds, got %d", result.ProcessingDuration.Microseconds(), processingDuration)
	}

	if detectionCount != len(detections) {
		t.Errorf("expected persisted detection count %d, got %d", len(detections), detectionCount)
	}

	assertJSONEqual(t, "result metadata", resultMetadata, result.ResultMetadata)

	var persistedDetectionCount int

	err = db.pool.QueryRow(ctx, ` SELECT COUNT(*) FROM detections WHERE result_id = $1 `, created.ResultID).Scan(&persistedDetectionCount)
	if err != nil {
		t.Fatalf("count persisted detections: %v", err)
	}

	if persistedDetectionCount != len(detections) {
		t.Errorf("expected %d persisted detections, got %d", len(detections), persistedDetectionCount)
	}
}

func TestCreateInferenceResultWithoutDetections(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "create-result-test-no-detections-" + uuid.NewString()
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

	result := InferenceResult{
		TaskID:             taskID,
		Status:             "success",
		CompletedAt:        time.Now().UTC().Truncate(time.Microsecond),
		ProcessingDuration: 250 * time.Millisecond,
	}

	created, err := db.CreateInferenceResult(ctx, result, nil)
	if err != nil {
		t.Fatalf("create inference result without detections: %v", err)
	}

	if created.ResultID == "" {
		t.Fatal("expected generated result ID")
	}

	if created.DetectionCount != 0 {
		t.Errorf("expected detection count 0, got %d", created.DetectionCount)
	}

	var (
		detectionCount          int
		persistedDetectionCount int
	)

	err = db.pool.QueryRow(ctx, ` SELECT detection_count FROM inference_results WHERE result_id = $1 `, created.ResultID).Scan(&detectionCount)
	if err != nil {
		t.Fatalf("get persisted detection count: %v", err)
	}

	err = db.pool.QueryRow(ctx, ` SELECT COUNT(*) FROM detections WHERE result_id = $1 `, created.ResultID).Scan(&persistedDetectionCount)
	if err != nil {
		t.Fatalf("count persisted detections: %v", err)
	}

	if detectionCount != 0 {
		t.Errorf("expected persisted detection count 0, got %d", detectionCount)
	}

	if persistedDetectionCount != 0 {
		t.Errorf("expected 0 detection records, got %d", persistedDetectionCount)
	}
}

func TestCreateInferenceResultRollsBackOnDetectionFailure(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "create-result-test-rollback-" + uuid.NewString()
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

	result := InferenceResult{
		TaskID:             taskID,
		Status:             "success",
		CompletedAt:        time.Now().UTC().Truncate(time.Microsecond),
		ProcessingDuration: 420 * time.Millisecond,
	}

	detections := []Detection{
		{
			ClassID:    0,
			ClassName:  "person",
			Confidence: 1.5, // Violates the database constraint.
			XMin:       0.1,
			YMin:       0.2,
			Width:      0.3,
			Height:     0.4,
		},
	}

	_, err := db.CreateInferenceResult(ctx, result, detections)
	if err == nil {
		t.Fatal("expected error when inserting invalid detection")
	}

	var resultCount int

	err = db.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM inference_results
		WHERE task_id = $1
	`, taskID).Scan(&resultCount)
	if err != nil {
		t.Fatalf("count inference results: %v", err)
	}

	if resultCount != 0 {
		t.Errorf("expected no persisted inference result, got %d", resultCount)
	}
}

func TestCreateInferenceResultAndCompleteTask(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "create-result-and-complete-task-test-" + uuid.NewString()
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

	result := InferenceResult{
		TaskID:             taskID,
		Status:             "success",
		CompletedAt:        time.Now().UTC(),
		ProcessingDuration: 420 * time.Millisecond,
		ResultMetadata:     []byte(`{"engine":"test"}`),
	}

	detections := []Detection{
		{
			ClassID:    0,
			ClassName:  "person",
			Confidence: 0.95,
			XMin:       0.1,
			YMin:       0.2,
			Width:      0.3,
			Height:     0.4,
		},
	}

	got, err := db.CreateInferenceResultAndCompleteTask(ctx, result, detections, 2)
	if err != nil {
		t.Fatalf("create inference result and complete task: %v", err)
	}

	if got.ResultID == "" {
		t.Fatal("expected result ID to be populated")
	}
	if got.DetectionCount != len(detections) {
		t.Errorf("expected detection count %d, got %d", len(detections), got.DetectionCount)
	}

	updatedTask, err := db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get completed inference task: %v", err)
	}

	if updatedTask.Status != InferenceTaskStatusCompleted {
		t.Errorf("expected task status %q, got %q", InferenceTaskStatusCompleted, updatedTask.Status)
	}
	if updatedTask.RetryCount != 2 {
		t.Errorf("expected retry count 2, got %d", updatedTask.RetryCount)
	}
	if updatedTask.CompletedAt == nil {
		t.Fatal("expected task completed_at to be set")
	}

	var detectionCount int
	err = db.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM detections
		WHERE result_id = $1
	`, got.ResultID).Scan(&detectionCount)
	if err != nil {
		t.Fatalf("count persisted detections: %v", err)
	}

	if detectionCount != len(detections) {
		t.Errorf("expected %d persisted detections, got %d", len(detections), detectionCount)
	}
}

func TestCreateInferenceResultAndCompleteTaskDuplicate(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "create-result-and-complete-duplicate-test-" + uuid.NewString()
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

	firstResult := InferenceResult{
		TaskID:             taskID,
		Status:             "success",
		CompletedAt:        time.Now().UTC(),
		ProcessingDuration: 420 * time.Millisecond,
		ResultMetadata:     []byte(`{"engine":"first"}`),
	}

	firstDetections := []Detection{
		{
			ClassID:    0,
			ClassName:  "person",
			Confidence: 0.95,
			XMin:       0.1,
			YMin:       0.2,
			Width:      0.3,
			Height:     0.4,
		},
	}

	created, err := db.CreateInferenceResultAndCompleteTask(ctx, firstResult, firstDetections, 2)
	if err != nil {
		t.Fatalf("create first inference result: %v", err)
	}

	if created.ResultID == "" {
		t.Fatal("expected generated result ID")
	}

	secondResult := InferenceResult{
		TaskID:             taskID,
		Status:             "success",
		CompletedAt:        time.Now().UTC(),
		ProcessingDuration: 900 * time.Millisecond,
		ResultMetadata:     []byte(`{"engine":"second"}`),
	}

	secondDetections := []Detection{
		{
			ClassID:    1,
			ClassName:  "helmet",
			Confidence: 0.87,
			XMin:       0.5,
			YMin:       0.2,
			Width:      0.2,
			Height:     0.3,
		},
	}

	_, err = db.CreateInferenceResultAndCompleteTask(ctx, secondResult, secondDetections, 9)
	if !errors.Is(err, ErrInferenceResultAlreadyExists) {
		t.Fatalf("expected ErrInferenceResultAlreadyExists, got %v", err)
	}

	var (
		resultCount    int
		detectionCount int
		resultID       string
		resultMetadata []byte
	)

	err = db.pool.QueryRow(ctx, `
	SELECT COUNT(*)
	FROM inference_results
	WHERE task_id = $1
`, taskID).Scan(&resultCount)
	if err != nil {
		t.Fatalf("count inference results: %v", err)
	}

	err = db.pool.QueryRow(ctx, `
	SELECT result_id::text, result_metadata
	FROM inference_results
	WHERE task_id = $1
`, taskID).Scan(&resultID, &resultMetadata)
	if err != nil {
		t.Fatalf("get persisted inference result: %v", err)
	}

	if resultCount != 1 {
		t.Errorf("expected 1 inference result, got %d", resultCount)
	}

	if resultID != created.ResultID {
		t.Errorf("expected original result ID %q, got %q", created.ResultID, resultID)
	}

	assertJSONEqual(t, "result metadata", resultMetadata, firstResult.ResultMetadata)

	err = db.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM detections
		WHERE result_id = $1
	`, created.ResultID).Scan(&detectionCount)
	if err != nil {
		t.Fatalf("count persisted detections: %v", err)
	}

	if detectionCount != len(firstDetections) {
		t.Errorf("expected %d original detections, got %d", len(firstDetections), detectionCount)
	}

	updatedTask, err := db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get completed inference task: %v", err)
	}

	if updatedTask.Status != InferenceTaskStatusCompleted {
		t.Errorf("expected task status %q, got %q", InferenceTaskStatusCompleted, updatedTask.Status)
	}

	if updatedTask.RetryCount != 2 {
		t.Errorf("expected original retry count 2, got %d", updatedTask.RetryCount)
	}

	if updatedTask.CompletedAt == nil {
		t.Fatal("expected task completed_at to remain set")
	}
}

func TestCreateInferenceResultAndCompleteTaskRollsBackOnTaskUpdateFailure(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "create-result-and-complete-task-rollback-test-" + uuid.NewString()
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

	_, err := db.pool.Exec(ctx, `
		CREATE OR REPLACE FUNCTION visp_test_fail_inference_task_update()
		RETURNS TRIGGER AS $$
		BEGIN
			RAISE EXCEPTION 'forced task update failure';
		END;
		$$ LANGUAGE plpgsql
	`)
	if err != nil {
		t.Fatalf("create test trigger function: %v", err)
	}

	_, err = db.pool.Exec(ctx, `
		CREATE TRIGGER visp_test_fail_inference_task_update
		BEFORE UPDATE ON inference_tasks
		FOR EACH ROW
		EXECUTE FUNCTION visp_test_fail_inference_task_update()
	`)
	if err != nil {
		t.Fatalf("create test trigger: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()

		_, _ = db.pool.Exec(cleanupCtx, `
			DROP TRIGGER IF EXISTS visp_test_fail_inference_task_update ON inference_tasks
		`)
		_, _ = db.pool.Exec(cleanupCtx, `
			DROP FUNCTION IF EXISTS visp_test_fail_inference_task_update()
		`)
	})

	result := InferenceResult{
		TaskID:      taskID,
		Status:      "success",
		CompletedAt: time.Now().UTC(),
	}

	_, err = db.CreateInferenceResultAndCompleteTask(ctx, result, nil, 2)
	if err == nil {
		t.Fatal("expected task update to fail")
	}

	var resultCount int
	err = db.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM inference_results
		WHERE task_id = $1
	`, taskID).Scan(&resultCount)
	if err != nil {
		t.Fatalf("count inference results: %v", err)
	}

	if resultCount != 0 {
		t.Errorf("expected no persisted inference result after rollback, got %d", resultCount)
	}

	updatedTask, err := db.GetInferenceTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get inference task: %v", err)
	}

	if updatedTask.Status != InferenceTaskStatusPending {
		t.Errorf("expected task status %q after rollback, got %q", InferenceTaskStatusPending, updatedTask.Status)
	}
	if updatedTask.RetryCount != 0 {
		t.Errorf("expected retry count 0 after rollback, got %d", updatedTask.RetryCount)
	}
	if updatedTask.CompletedAt != nil {
		t.Errorf("expected completed_at to remain nil after rollback, got %v", *updatedTask.CompletedAt)
	}
}

func TestGetInferenceResult(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "get-result-test-" + uuid.NewString()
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

	result := InferenceResult{
		TaskID:             taskID,
		Status:             "success",
		CompletedAt:        time.Now().UTC().Truncate(time.Microsecond),
		ProcessingDuration: 420 * time.Millisecond,
		ResultMetadata:     []byte(`{"engine_version":"1.0"}`),
	}

	created, err := db.CreateInferenceResult(ctx, result, nil)
	if err != nil {
		t.Fatalf("create inference result: %v", err)
	}

	got, err := db.GetInferenceResult(ctx, created.ResultID)
	if err != nil {
		t.Fatalf("get inference result: %v", err)
	}

	if got.ResultID != created.ResultID {
		t.Errorf("expected result ID %q, got %q", created.ResultID, got.ResultID)
	}

	if got.TaskID != result.TaskID {
		t.Errorf("expected task ID %q, got %q", result.TaskID, got.TaskID)
	}

	if got.Status != result.Status {
		t.Errorf("expected status %q, got %q", result.Status, got.Status)
	}

	if !got.CompletedAt.Equal(result.CompletedAt) {
		t.Errorf("expected completed_at %v, got %v", result.CompletedAt, got.CompletedAt)
	}

	if got.ProcessingDuration != result.ProcessingDuration {
		t.Errorf("expected processing duration %v, got %v", result.ProcessingDuration, got.ProcessingDuration)
	}

	if got.DetectionCount != 0 {
		t.Errorf("expected detection count 0, got %d", got.DetectionCount)
	}

	assertJSONEqual(t, "result metadata", got.ResultMetadata, result.ResultMetadata)
}

func TestGetInferenceResultNotFound(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "get-result-not-found-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resultID := uuid.NewString()

	_, err := db.GetInferenceResult(ctx, resultID)
	if !isNoRowsError(err) {
		t.Errorf("expected pgx.ErrNoRows, got %v", err)
	}
}

func TestGetInferenceResultWithDetections(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "get-result-with-detections-test-" + uuid.NewString()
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

	result := InferenceResult{
		TaskID:             taskID,
		Status:             "success",
		CompletedAt:        time.Now().UTC().Truncate(time.Microsecond),
		ProcessingDuration: 420 * time.Millisecond,
		ResultMetadata:     []byte(`{"engine_version":"1.0"}`),
	}

	expectedDetections := []Detection{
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
			ClassID:    1,
			ClassName:  "helmet",
			Confidence: 0.87,
			XMin:       0.5,
			YMin:       0.2,
			Width:      0.2,
			Height:     0.3,
		},
	}

	created, err := db.CreateInferenceResult(ctx, result, expectedDetections)
	if err != nil {
		t.Fatalf("create inference result: %v", err)
	}

	got, detections, err := db.GetInferenceResultWithDetections(ctx, created.ResultID)
	if err != nil {
		t.Fatalf("get inference result with detections: %v", err)
	}

	if got.ResultID != created.ResultID {
		t.Errorf("expected result ID %q, got %q", created.ResultID, got.ResultID)
	}

	if got.TaskID != result.TaskID {
		t.Errorf("expected task ID %q, got %q", result.TaskID, got.TaskID)
	}

	if got.Status != result.Status {
		t.Errorf("expected status %q, got %q", result.Status, got.Status)
	}

	if !got.CompletedAt.Equal(result.CompletedAt) {
		t.Errorf("expected completed_at %v, got %v", result.CompletedAt, got.CompletedAt)
	}

	if got.ProcessingDuration != result.ProcessingDuration {
		t.Errorf("expected processing duration %v, got %v", result.ProcessingDuration, got.ProcessingDuration)
	}

	if got.DetectionCount != len(expectedDetections) {
		t.Errorf("expected detection count %d, got %d", len(expectedDetections), got.DetectionCount)
	}

	assertJSONEqual(t, "result metadata", got.ResultMetadata, result.ResultMetadata)

	if len(detections) != len(expectedDetections) {
		t.Fatalf("expected %d detections, got %d", len(expectedDetections), len(detections))
	}

	for i, expected := range expectedDetections {
		actual := detections[i]

		if actual.DetectionID == "" {
			t.Errorf("detection %d: expected generated detection ID", i)
		}

		if actual.ResultID != created.ResultID {
			t.Errorf("detection %d: expected result ID %q, got %q", i, created.ResultID, actual.ResultID)
		}

		if actual.ClassID != expected.ClassID {
			t.Errorf("detection %d: expected class ID %d, got %d", i, expected.ClassID, actual.ClassID)
		}

		if actual.ClassName != expected.ClassName {
			t.Errorf("detection %d: expected class name %q, got %q", i, expected.ClassName, actual.ClassName)
		}

		if actual.Confidence != expected.Confidence {
			t.Errorf("detection %d: expected confidence %f, got %f", i, expected.Confidence, actual.Confidence)
		}

		if actual.XMin != expected.XMin {
			t.Errorf("detection %d: expected x_min %f, got %f", i, expected.XMin, actual.XMin)
		}

		if actual.YMin != expected.YMin {
			t.Errorf("detection %d: expected y_min %f, got %f", i, expected.YMin, actual.YMin)
		}

		if actual.Width != expected.Width {
			t.Errorf("detection %d: expected width %f, got %f", i, expected.Width, actual.Width)
		}

		if actual.Height != expected.Height {
			t.Errorf("detection %d: expected height %f, got %f", i, expected.Height, actual.Height)
		}
	}
}

func TestGetInferenceResultWithDetectionsNotFound(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "get-result-with-detections-not-found-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resultID := uuid.NewString()

	_, _, err := db.GetInferenceResultWithDetections(ctx, resultID)
	if !isNoRowsError(err) {
		t.Errorf("expected pgx.ErrNoRows, got %v", err)
	}
}

func TestListDetections(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixture := createInferenceTaskTestFixture(t, db, prefix)

	capturedAt := time.Now().UTC().Truncate(time.Microsecond)

	// Update the fixture image timestamp to a known value.
	_, err := db.pool.Exec(ctx, `
		UPDATE images
		SET captured_at = $2
		WHERE image_id = $1
	`, fixture.ImageID, capturedAt)
	if err != nil {
		t.Fatalf("update image capture time: %v", err)
	}

	createdAt := time.Now().UTC().Truncate(time.Microsecond)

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

	expectedDetections := []Detection{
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
			ClassID:    1,
			ClassName:  "helmet",
			Confidence: 0.87,
			XMin:       0.5,
			YMin:       0.2,
			Width:      0.2,
			Height:     0.3,
		},
	}

	result := InferenceResult{
		TaskID:             taskID,
		Status:             "success",
		CompletedAt:        time.Now().UTC().Truncate(time.Microsecond),
		ProcessingDuration: 420 * time.Millisecond,
		ResultMetadata:     []byte(`{"engine_version":"1.0"}`),
	}

	created, err := db.CreateInferenceResult(ctx, result, expectedDetections)
	if err != nil {
		t.Fatalf("create inference result: %v", err)
	}

	records, err := db.ListDetections(ctx, DetectionQuery{ModelID: fixture.ModelID})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	if len(records) != len(expectedDetections) {
		t.Fatalf("expected %d detections, got %d", len(expectedDetections), len(records))
	}

	for i, expected := range expectedDetections {
		actual := records[i]

		if actual.DetectionID == "" {
			t.Errorf("detection %d: expected generated detection ID", i)
		}

		if actual.ResultID != created.ResultID {
			t.Errorf("detection %d: expected result ID %q, got %q", i, created.ResultID, actual.ResultID)
		}

		if actual.ClassID != expected.ClassID {
			t.Errorf("detection %d: expected class ID %d, got %d", i, expected.ClassID, actual.ClassID)
		}

		if actual.ClassName != expected.ClassName {
			t.Errorf("detection %d: expected class name %q, got %q", i, expected.ClassName, actual.ClassName)
		}

		if actual.Confidence != expected.Confidence {
			t.Errorf("detection %d: expected confidence %f, got %f", i, expected.Confidence, actual.Confidence)
		}

		if actual.CameraID != "" && actual.CameraID == fixture.ImageID {
			t.Errorf("detection %d: camera ID unexpectedly matches image ID", i)
		}

		if actual.ImageID != fixture.ImageID {
			t.Errorf("detection %d: expected image ID %q, got %q", i, fixture.ImageID, actual.ImageID)
		}

		if !actual.CapturedAt.Equal(capturedAt) {
			t.Errorf("detection %d: expected captured_at %v, got %v", i, capturedAt, actual.CapturedAt)
		}

		if actual.TaskID != taskID {
			t.Errorf("detection %d: expected task ID %q, got %q", i, taskID, actual.TaskID)
		}

		if actual.CameraSubscriptionID != fixture.CameraSubscriptionID {
			t.Errorf("detection %d: expected camera subscription ID %q, got %q", i, fixture.CameraSubscriptionID, actual.CameraSubscriptionID)
		}

		if actual.ModelID != fixture.ModelID {
			t.Errorf("detection %d: expected model ID %q, got %q", i, fixture.ModelID, actual.ModelID)
		}

		if actual.SubscriptionID == "" {
			t.Errorf("detection %d: expected subscription ID", i)
		}

		assertJSONEqual(t, "model snapshot", actual.ModelSnapshot, fixture.ModelSnapshot)
		assertJSONEqual(t, "subscription snapshot", actual.SubscriptionSnapshot, fixture.SubscriptionSnapshot)
	}
}
