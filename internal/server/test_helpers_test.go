package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/NebojsaJovanovic95/VISP/internal/database"
	"github.com/NebojsaJovanovic95/VISP/internal/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Test fixture types.

type testAssignment struct {
	CameraSubscriptionID string
	SubscriptionID       string
	ModelID              string
}

// Test fixture dependencies.

func newIntegrationDependencies(t *testing.T) (*Server, *pgxpool.Pool) {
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

	pool, err := pgxpool.New(ctx, testPostgresURL(
		cfg.Database.Host,
		cfg.Database.Port,
		cfg.Database.Name,
		cfg.Database.User,
		cfg.Database.Password,
		cfg.Database.SSLMode,
	))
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

func newTestObjectStorage(
	t *testing.T,
	handler http.Handler,
) *storage.Storage {
	t.Helper()

	s3Server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}

		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(s3Server.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	objectStorage, err := storage.New(ctx, config.ObjectStorageConfig{
		Endpoint:  s3Server.URL,
		Region:    "us-east-1",
		Bucket:    "visp",
		AccessKey: "test-access-key",
		SecretKey: "test-secret-key",
	})
	if err != nil {
		t.Fatalf("create test object storage: %v", err)
	}

	return objectStorage
}

func testPostgresURL(
	host string,
	port string,
	databaseName string,
	username string,
	password string,
	sslMode string,
) string {
	if host == "" {
		host = "localhost"
	}

	if port == "" {
		port = "5432"
	}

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

// Test fixture helpers.

func createTestCamera(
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
		t.Fatalf("create test camera: %v", err)
	}

	return cameraID
}

func createTestModel(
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
		t.Fatalf("create test model: %v", err)
	}

	return modelID
}

func createTestAssignment(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	prefix string,
	cameraID string,
	modelID string,
	name string,
	maxImageAge string,
) testAssignment {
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
		t.Fatalf("create test subscription: %v", err)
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
		t.Fatalf("create test camera subscription: %v", err)
	}

	return testAssignment{
		CameraSubscriptionID: cameraSubscriptionID,
		SubscriptionID:       subscriptionID,
		ModelID:              modelID,
	}
}

func createTestImage(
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
		t.Fatalf("create test image: %v", err)
	}

	return imageID
}

func createTestInferenceTask(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	assignment testAssignment,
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
		t.Fatalf("create test inference task: %v", err)
	}

	return taskID
}

func newInferenceResultPersistenceFixture(t *testing.T) (*Server, *pgxpool.Pool, context.Context, string) {
	t.Helper()

	server, pool := newIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)

	prefix := "inference-result-" + uuid.NewString() + "-"

	registerTestCleanup(t, pool, prefix)

	cameraID := createTestCamera(t, ctx, pool, prefix+"camera")
	modelID := createTestModel(t, ctx, pool, prefix+"model")

	assignment := createTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID, "assignment", "",
	)

	imageID := createTestImage(
		t, ctx, pool, cameraID, time.Now().UTC(),
	)

	taskID := createTestInferenceTask(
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

// Test data cleanup.

func registerTestCleanup(
	t *testing.T,
	pool *pgxpool.Pool,
	prefix string,
) {
	t.Helper()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		queries := []string{
			// Detections.
			`
				DELETE FROM detections
				WHERE result_id IN (
					SELECT ir.result_id
					FROM inference_results ir
					JOIN inference_tasks it ON it.task_id = ir.task_id
					JOIN camera_subscriptions cs
						ON cs.camera_subscription_id = it.camera_subscription_id
					JOIN cameras c ON c.camera_id = cs.camera_id
					WHERE left(c.camera_name, length($1)) = $1
				)
			`,
			// Inference results.
			`
				DELETE FROM inference_results
				WHERE task_id IN (
					SELECT it.task_id
					FROM inference_tasks it
					JOIN camera_subscriptions cs
						ON cs.camera_subscription_id = it.camera_subscription_id
					JOIN cameras c ON c.camera_id = cs.camera_id
					WHERE left(c.camera_name, length($1)) = $1
				)
			`,
			// Inference tasks.
			`
				DELETE FROM inference_tasks
				WHERE camera_subscription_id IN (
					SELECT cs.camera_subscription_id
					FROM camera_subscriptions cs
					JOIN cameras c ON c.camera_id = cs.camera_id
					WHERE left(c.camera_name, length($1)) = $1
				)
			`,
			// Images.
			`
				DELETE FROM images
				WHERE camera_id IN (
					SELECT camera_id
					FROM cameras
					WHERE left(camera_name, length($1)) = $1
				)
			`,
			// Camera subscriptions.
			`
				DELETE FROM camera_subscriptions
				WHERE camera_id IN (
					SELECT camera_id
					FROM cameras
					WHERE left(camera_name, length($1)) = $1
				)
			`,
			// Subscriptions.
			`
				DELETE FROM subscriptions
				WHERE left(subscription_name, length($1)) = $1
			`,
			// Models.
			`
				DELETE FROM models
				WHERE left(model_name, length($1)) = $1
			`,
			// Cameras.
			`
				DELETE FROM cameras
				WHERE left(camera_name, length($1)) = $1
			`,
		}

		for _, query := range queries {
			if _, err := pool.Exec(ctx, query, prefix); err != nil {
				t.Errorf("clean up server test data: %v", err)
			}
		}
	})
}

func assertHealthResponse(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if rec.Body.String() != "OK" {
		t.Errorf("expected body %q, got %q", "OK", rec.Body.String())
	}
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
