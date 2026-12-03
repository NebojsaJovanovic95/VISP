package server

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/NebojsaJovanovic95/VISP/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type schedulerTestAssignment struct {
	CameraSubscriptionID string
	SubscriptionID       string
	ModelID              string
}

func TestScheduleInferenceForCamera(t *testing.T) {
	server, pool := newSchedulerIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	prefix := "scheduler-integration-" + uuid.NewString() + "-"
	registerSchedulerIntegrationCleanup(t, pool, prefix)

	cameraID := createSchedulerTestCamera(t, ctx, pool, prefix+"camera")
	modelID := createSchedulerTestModel(t, ctx, pool, prefix+"model")

	// Create assignments with different scheduling conditions.
	firstTask := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "first-task", "15 minutes",
	)
	notDue := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "not-due", "15 minutes",
	)
	due := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "due", "15 minutes",
	)
	staleImage := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "stale-image", "5 minutes",
	)
	unrestrictedAge := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "unrestricted-age", "",
	)
	duplicate := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "duplicate", "15 minutes",
	)

	now := time.Now().UTC()

	// The latest image is ten minutes old.
	// It is eligible for the 15-minute assignments but not the 5-minute one.
	latestImageID := createSchedulerTestImage(
		t, ctx, pool, cameraID, now.Add(-10*time.Minute),
	)

	// Older image used by assignments that already have task history.
	olderImageID := createSchedulerTestImage(
		t, ctx, pool, cameraID, now.Add(-time.Hour),
	)

	// This assignment has a task, but its 30-second interval has not elapsed.
	createSchedulerTestTask(
		t, ctx, pool, notDue, olderImageID, now.Add(-10*time.Second),
	)

	// This assignment has a task whose interval has elapsed.
	createSchedulerTestTask(
		t, ctx, pool, due, olderImageID, now.Add(-time.Minute),
	)

	// This assignment already has a task for the latest image.
	// Its interval has elapsed, but the unique constraint must prevent a duplicate.
	createSchedulerTestTask(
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

	expectedCreatedAssignments := []schedulerTestAssignment{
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
	expectedUnchangedAssignments := []schedulerTestAssignment{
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
		assignment schedulerTestAssignment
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
	server, pool := newSchedulerIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	prefix := "scheduler-no-image-" + uuid.NewString() + "-"
	registerSchedulerIntegrationCleanup(t, pool, prefix)

	cameraID := createSchedulerTestCamera(t, ctx, pool, prefix+"camera")
	modelID := createSchedulerTestModel(t, ctx, pool, prefix+"model")

	createSchedulerTestAssignment(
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

// Integration test dependencies and fixture helpers.

func newSchedulerIntegrationDependencies(
	t *testing.T,
) (*Server, *pgxpool.Pool) {
	t.Helper()

	if os.Getenv("POSTGRES_PASSWORD") == "" {
		t.Skip("PostgreSQL environment variables are not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}

	db, err := database.New(ctx, cfg.Database)
	if err != nil {
		t.Fatalf("connect to PostgreSQL: %v", err)
	}

	pool, err := pgxpool.New(ctx, schedulerTestPostgresURL(t))
	if err != nil {
		db.Close()
		t.Fatalf("create PostgreSQL test pool: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		db.Close()
		t.Fatalf("ping PostgreSQL test pool: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		db.Close()
	})

	return &Server{db: db}, pool
}

func schedulerTestPostgresURL(t *testing.T) string {
	t.Helper()

	host := os.Getenv("POSTGRES_HOST")
	if host == "" {
		host = "localhost"
	}

	port := os.Getenv("POSTGRES_PORT")
	if port == "" {
		port = "5432"
	}

	databaseName := os.Getenv("POSTGRES_DB")
	username := os.Getenv("POSTGRES_USER")
	password := os.Getenv("POSTGRES_PASSWORD")

	if databaseName == "" || username == "" {
		t.Fatal("POSTGRES_DB and POSTGRES_USER must be configured")
	}

	sslMode := os.Getenv("POSTGRES_SSLMODE")
	if sslMode == "" {
		sslMode = "disable"
	}

	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(username, password),
		Host:   net.JoinHostPort(host, port),
		Path:   "/" + databaseName,
	}

	query := u.Query()
	query.Set("sslmode", sslMode)
	u.RawQuery = query.Encode()

	return u.String()
}

func registerSchedulerIntegrationCleanup(
	t *testing.T,
	pool *pgxpool.Pool,
	prefix string,
) {
	t.Helper()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		statements := []string{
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

		for _, statement := range statements {
			if _, err := pool.Exec(ctx, statement, prefix+"%"); err != nil {
				t.Errorf("clean up scheduler integration test data: %v", err)
				return
			}
		}
	})
}

func createSchedulerTestCamera(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	name string,
) string {
	t.Helper()

	var cameraID string

	err := pool.QueryRow(ctx, `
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
		t.Fatalf("create scheduler test camera: %v", err)
	}

	return cameraID
}

func createSchedulerTestModel(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	name string,
) string {
	t.Helper()

	var modelID string

	err := pool.QueryRow(ctx, `
		INSERT INTO models (
			model_name,
			model_reference,
			model_type,
			version,
			status
		)
		VALUES ($1, $2, 'object-detection', '1.0.0', 'active')
		RETURNING model_id::text
	`,
		name,
		"reference-"+name,
	).Scan(&modelID)
	if err != nil {
		t.Fatalf("create scheduler test model: %v", err)
	}

	return modelID
}

func createSchedulerTestAssignment(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	prefix string,
	cameraID string,
	modelID string,
	name string,
	maxImageAge string,
) schedulerTestAssignment {
	t.Helper()

	var subscriptionID string

	err := pool.QueryRow(ctx, `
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
			'active',
			NULLIF($3, '')::interval
		)
		RETURNING subscription_id::text
	`,
		prefix+name,
		modelID,
		maxImageAge,
	).Scan(&subscriptionID)
	if err != nil {
		t.Fatalf("create scheduler test subscription: %v", err)
	}

	var cameraSubscriptionID string

	err = pool.QueryRow(ctx, `
		INSERT INTO camera_subscriptions (
			camera_id,
			subscription_id,
			status
		)
		VALUES ($1, $2, 'active')
		RETURNING camera_subscription_id::text
	`,
		cameraID,
		subscriptionID,
	).Scan(&cameraSubscriptionID)
	if err != nil {
		t.Fatalf("create scheduler test CameraSubscription: %v", err)
	}

	return schedulerTestAssignment{
		CameraSubscriptionID: cameraSubscriptionID,
		SubscriptionID:       subscriptionID,
		ModelID:              modelID,
	}
}

func createSchedulerTestImage(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	cameraID string,
	capturedAt time.Time,
) string {
	t.Helper()

	imageID := uuid.NewString()

	_, err := pool.Exec(ctx, `
		INSERT INTO images (
			image_id,
			image_reference,
			camera_id,
			camera_snapshot,
			captured_at,
			file_available
		)
		VALUES ($1, $2, $3, '{}'::jsonb, $4, TRUE)
	`,
		imageID,
		"frames/"+imageID+".png",
		cameraID,
		capturedAt,
	)
	if err != nil {
		t.Fatalf("create scheduler test image: %v", err)
	}

	return imageID
}

func createSchedulerTestTask(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	assignment schedulerTestAssignment,
	imageID string,
	createdAt time.Time,
) string {
	t.Helper()

	var taskID string

	err := pool.QueryRow(ctx, `
		INSERT INTO inference_tasks (
			image_id,
			camera_subscription_id,
			model_id,
			subscription_snapshot,
			model_snapshot,
			status,
			created_at
		)
		VALUES ($1, $2, $3, '{}'::jsonb, '{}'::jsonb, 'pending', $4)
		RETURNING task_id::text
	`,
		imageID,
		assignment.CameraSubscriptionID,
		assignment.ModelID,
		createdAt,
	).Scan(&taskID)
	if err != nil {
		t.Fatalf("create scheduler test inference task: %v", err)
	}

	return taskID
}
