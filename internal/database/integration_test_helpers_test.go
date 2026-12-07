package database

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/google/uuid"
)

// Test fixture helpers.

func createTestCamera(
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

func createTestImage(
	t *testing.T,
	db *Database,
	prefix string,
	cameraID string,
	capturedAt time.Time,
) string {
	t.Helper()

	imageID := uuid.NewString()

	if err := db.CreateImage(context.Background(), imageID, prefix+imageID+".png", cameraID, capturedAt); err != nil {
		t.Fatalf("create image: %v", err)
	}

	return imageID
}

func createTestModel(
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

func createTestSubscription(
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

func createTestCameraSubscription(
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

func createTestTask(
	t *testing.T,
	db *Database,
	imageID string,
	cameraSubscriptionID string,
	modelID string,
	status string,
	createdAt time.Time,
	submittedAt *time.Time,
) string {
	t.Helper()

	ctx := context.Background()

	var submittedAtValue any
	if submittedAt != nil {
		submittedAtValue = *submittedAt
	}

	var taskID string
	err := db.pool.QueryRow(ctx, `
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
		RETURNING task_id::text
	`,
		imageID,
		cameraSubscriptionID,
		modelID,
		status,
		createdAt,
		submittedAtValue,
	).Scan(&taskID)
	if err != nil {
		t.Fatalf("create test inference task: %v", err)
	}

	return taskID
}

// createInferenceTaskTestFixture creates the records required to create an inference task.
func createInferenceTaskTestFixture(t *testing.T, db *Database, prefix string) InferenceTask {
	t.Helper()

	cameraID := createTestCamera(t, db, prefix+"camera")
	modelID := createTestModel(t, db, prefix+"model", "active")
	subscriptionID := createTestSubscription(t, db, prefix+"subbsciption", modelID, "active", "30")
	cameraSubscriptionID := createTestCameraSubscription(t, db, cameraID, subscriptionID, "active")
	imageID := createTestImage(t, db, prefix, cameraID, time.Now())

	return InferenceTask{
		ImageID:              imageID,
		CameraSubscriptionID: cameraSubscriptionID,
		ModelID:              modelID,
		SubscriptionSnapshot: []byte(`{"subscription_name":"Test Subscription"}`),
		ModelSnapshot:        []byte(`{"model_name":"Test Model"}`),
	}
}

func createLatestImageTestCamera(t *testing.T, db *Database) string {
	t.Helper()

	ctx := context.Background()

	var cameraID string

	err := db.pool.QueryRow(ctx, `
		INSERT INTO cameras (
			camera_name,
			rtsp_url,
			status,
			acquisition_interval
		)
		VALUES ($1, $2, 'active', INTERVAL '5 seconds')
		RETURNING camera_id::text
	`,
		"LatestImageTest-"+uuid.NewString(),
		"rtsp://example.invalid/"+uuid.NewString(),
	).Scan(&cameraID)
	if err != nil {
		t.Fatalf("create test camera: %v", err)
	}

	t.Cleanup(func() {
		if _, err := db.pool.Exec(
			context.Background(),
			`DELETE FROM images WHERE camera_id = $1`,
			cameraID,
		); err != nil {
			t.Errorf("delete test images: %v", err)
		}

		if _, err := db.pool.Exec(
			context.Background(),
			`DELETE FROM cameras WHERE camera_id = $1`,
			cameraID,
		); err != nil {
			t.Errorf("delete test camera: %v", err)
		}
	})

	return cameraID
}

func registerTestCleanup(t *testing.T, db *Database, prefix string) {
	t.Helper()

	t.Cleanup(func() {
		ctx := context.Background()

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
			if _, err := db.pool.Exec(ctx, query, prefix); err != nil {
				t.Errorf("clean up test data: %v", err)
			}
		}
	})
}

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
