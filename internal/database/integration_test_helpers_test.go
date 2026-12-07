package database

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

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

func registerCameraSubscriptionTestCleanup(t *testing.T, db *Database, prefix string) {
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

func createInferenceResultTestTask(t *testing.T, db *Database, ctx context.Context) string {
	t.Helper()

	fixture := createInferenceTaskTestFixture(t, db)

	task, err := db.CreateInferenceTask(ctx, fixture)
	if err != nil {
		t.Fatalf("create inference task: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()

		_, err := db.pool.Exec(cleanupCtx, `
		DELETE FROM detections
		WHERE result_id IN (
			SELECT result_id
			FROM inference_results
			WHERE task_id = $1
		)
	`, task.TaskID)
		if err != nil {
			t.Errorf("delete inference detections: %v", err)
		}

		_, err = db.pool.Exec(cleanupCtx, `
		DELETE FROM inference_results
		WHERE task_id = $1
	`, task.TaskID)
		if err != nil {
			t.Errorf("delete inference result: %v", err)
		}

		_, err = db.pool.Exec(cleanupCtx, `
		DELETE FROM inference_tasks WHERE task_id = $1
	`, task.TaskID)
		if err != nil {
			t.Errorf("delete inference task: %v", err)
		}
	})

	return task.TaskID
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
