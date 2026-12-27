package database

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestNew(t *testing.T) {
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
		t.Fatalf("connect to PostgreSQL: %v", err)
	}
	defer db.Close()
}

func TestImageRequiresExistingCamera(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	withTransaction(t, db, func(ctx context.Context, tx pgx.Tx) {
		_, err := tx.Exec(ctx, `
			INSERT INTO images (
				image_reference,
				camera_id,
				camera_snapshot,
				captured_at
			)
			VALUES ($1, $2, $3, NOW())
		`,
			"test-image",
			uuid.NewString(),
			"{}",
		)

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Fatalf("expected PostgreSQL error, got: %v", err)
		}

		if pgErr.Code != "23503" {
			t.Errorf("expected foreign key violation (23503), got %s", pgErr.Code)
		}
	})
}

func TestCameraAcquisitionIntervalMustBePositive(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	withTransaction(t, db, func(ctx context.Context, tx pgx.Tx) {
		_, err := tx.Exec(ctx, `
			INSERT INTO cameras (
				camera_name,
				rtsp_url,
				status,
				acquisition_interval
			)
			VALUES ($1, $2, $3, INTERVAL '0 seconds')
		`, "Test Camera", "rtsp://localhost/test", "active")

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Fatalf("expected PostgreSQL error, got: %v", err)
		}

		if pgErr.Code != "23514" {
			t.Errorf("expected check constraint violation (23514), got %s", pgErr.Code)
		}
	})
}

func TestCameraSubscriptionMustBeUnique(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	prefix := "test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	cameraID := createTestCamera(t, db, prefix+"camera")
	modelID := createTestModel(t, db, prefix+"model", "active")
	subscriptionID := createTestSubscription(
		t, db, prefix+"subscription", modelID, "active", "30",
	)
	createTestCameraSubscription(t, db, cameraID, subscriptionID, "active")

	withTransaction(t, db, func(ctx context.Context, tx pgx.Tx) {
		_, err := tx.Exec(ctx, `
			INSERT INTO camera_subscriptions (
				camera_id,
				subscription_id,
				status
			)
			VALUES ($1, $2, $3)
		`, cameraID, subscriptionID, "active")

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Fatalf("expected PostgreSQL error, got: %v", err)
		}

		if pgErr.Code != "23505" {
			t.Errorf("expected unique constraint violation (23505), got %s", pgErr.Code)
		}
	})
}

func TestDetectionConfidenceMustBeValid(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	prefix := "test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	fixture := createInferenceResultTestFixture(t, db, prefix, nil)

	withTransaction(t, db, func(ctx context.Context, tx pgx.Tx) {
		_, err := tx.Exec(ctx, `
			INSERT INTO detections (
				result_id,
				class_id,
				class_name,
				confidence,
				x_min,
				y_min,
				width,
				height
			)
			VALUES ($1, 0, 'helmet', 1.5, 0.1, 0.1, 0.2, 0.2)
		`, fixture.ResultID)

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Fatalf("expected PostgreSQL error, got %v", err)
		}

		if pgErr.Code != "23514" {
			t.Errorf("expected check constraint violation (23514), got %s", pgErr.Code)
		}
	})
}

func TestDetectionBoundingBoxMustBeWithinImage(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	prefix := "test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	fixture := createInferenceResultTestFixture(t, db, prefix, nil)

	withTransaction(t, db, func(ctx context.Context, tx pgx.Tx) {
		_, err := tx.Exec(ctx, `
			INSERT INTO detections (
				result_id,
				class_id,
				class_name,
				confidence,
				x_min,
				y_min,
				width,
				height
			)
			VALUES ($1, 0, 'helmet', 0.9, 0.8, 0.1, 0.3, 0.2)
		`, fixture.ResultID)

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Fatalf("expected PostgreSQL error, got %v", err)
		}

		if pgErr.Code != "23514" {
			t.Errorf("expected check constraint violation (23514), got %s", pgErr.Code)
		}
	})
}

func withTransaction(t *testing.T, db *Database, test func(context.Context, pgx.Tx)) {
	t.Helper()

	ctx := context.Background()

	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}

	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("rollback transaction: %v", err)
		}
	}()

	test(ctx, tx)
}
