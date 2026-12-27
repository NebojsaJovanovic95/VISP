package database

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestCreateImage(t *testing.T) {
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

	var cameraID string

	err = db.pool.QueryRow(ctx, `
		INSERT INTO cameras (
			camera_name,
			rtsp_url,
			location,
			status,
			acquisition_interval
		)
		VALUES ($1, $2, $3, $4, INTERVAL '5 seconds')
		RETURNING camera_id::text
	`,
		"CreateImage Test",
		"rtsp://localhost/test",
		"Test Location",
		"active",
	).Scan(&cameraID)
	if err != nil {
		t.Fatalf("insert test camera: %v", err)
	}

	imageID := uuid.NewString()
	imageReference := "frames/" + imageID + ".png"
	capturedAt := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)

	defer func() {
		_, err := db.pool.Exec(ctx,
			`DELETE FROM images WHERE image_id = $1`,
			imageID,
		)
		if err != nil {
			t.Errorf("delete test image: %v", err)
		}

		_, err = db.pool.Exec(ctx,
			`DELETE FROM cameras WHERE camera_id = $1`,
			cameraID,
		)
		if err != nil {
			t.Errorf("delete test camera: %v", err)
		}
	}()

	err = db.CreateImage(ctx, imageID, imageReference, cameraID, capturedAt)
	if err != nil {
		t.Fatalf("create image: %v", err)
	}

	var (
		gotReference     string
		gotCameraID      string
		gotSnapshot      []byte
		gotCaptured      time.Time
		gotFileAvailable bool
	)

	err = db.pool.QueryRow(ctx, `
		SELECT
			image_reference,
			camera_id::text,
			camera_snapshot,
			captured_at,
			file_available
		FROM images
		WHERE image_id = $1
	`, imageID).Scan(
		&gotReference,
		&gotCameraID,
		&gotSnapshot,
		&gotCaptured,
		&gotFileAvailable,
	)
	if err != nil {
		t.Fatalf("query created image: %v", err)
	}

	if gotReference != imageReference {
		t.Errorf("expected image reference %q, got %q", imageReference, gotReference)
	}

	if gotCameraID != cameraID {
		t.Errorf("expected camera ID %q, got %q", cameraID, gotCameraID)
	}

	if !gotCaptured.Equal(capturedAt) {
		t.Errorf("expected captured_at %v, got %v", capturedAt, gotCaptured)
	}

	if !gotFileAvailable {
		t.Error("expected file_available to default to true")
	}

	var snapshot map[string]any
	if err := json.Unmarshal(gotSnapshot, &snapshot); err != nil {
		t.Fatalf("decode camera snapshot: %v", err)
	}

	expectedSnapshot := map[string]string{
		"camera_name": "CreateImage Test",
		"rtsp_url":    "rtsp://localhost/test",
		"location":    "Test Location",
		"status":      "active",
	}

	for key, expected := range expectedSnapshot {
		if snapshot[key] != expected {
			t.Errorf("expected snapshot %s=%q, got %v", key, expected, snapshot[key])
		}
	}
}

func TestCreateImageRequiresExistingCamera(t *testing.T) {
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

	imageID := uuid.NewString()
	cameraID := uuid.NewString()

	err = db.CreateImage(
		ctx,
		imageID,
		"frames/"+imageID+".png",
		cameraID,
		time.Now(),
	)
	if err == nil {
		t.Fatal("expected an error for a nonexistent camera")
	}
}

func TestGetImage(t *testing.T) {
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

	var cameraID string

	err = db.pool.QueryRow(ctx, `
		INSERT INTO cameras (
			camera_name,
			rtsp_url,
			location,
			status,
			acquisition_interval
		)
		VALUES ($1, $2, $3, $4, INTERVAL '5 seconds')
		RETURNING camera_id::text
	`,
		"GetImage Test",
		"rtsp://localhost/test",
		"Test Location",
		"active",
	).Scan(&cameraID)
	if err != nil {
		t.Fatalf("insert test camera: %v", err)
	}

	imageID := uuid.NewString()
	imageReference := "frames/" + imageID + ".png"
	capturedAt := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)

	defer func() {
		_, err := db.pool.Exec(ctx,
			`DELETE FROM images WHERE image_id = $1`,
			imageID,
		)
		if err != nil {
			t.Errorf("delete test image: %v", err)
		}

		_, err = db.pool.Exec(ctx,
			`DELETE FROM cameras WHERE camera_id = $1`,
			cameraID,
		)
		if err != nil {
			t.Errorf("delete test camera: %v", err)
		}
	}()

	err = db.CreateImage(ctx, imageID, imageReference, cameraID, capturedAt)
	if err != nil {
		t.Fatalf("create image: %v", err)
	}

	image, err := db.GetImage(ctx, imageID)
	if err != nil {
		t.Fatalf("get image: %v", err)
	}

	if image.ImageID != imageID {
		t.Errorf("expected image ID %q, got %q", imageID, image.ImageID)
	}

	if image.ImageReference != imageReference {
		t.Errorf(
			"expected image reference %q, got %q",
			imageReference,
			image.ImageReference,
		)
	}

	if image.CameraID != cameraID {
		t.Errorf("expected camera ID %q, got %q", cameraID, image.CameraID)
	}

	if !image.FileAvailable {
		t.Error("expected image file to be available after creation")
	}

	if !image.CapturedAt.Equal(capturedAt) {
		t.Errorf("expected captured_at %v, got %v", capturedAt, image.CapturedAt)
	}

	var snapshot map[string]any
	if err := json.Unmarshal(image.CameraSnapshot, &snapshot); err != nil {
		t.Fatalf("decode camera snapshot: %v", err)
	}

	if snapshot["camera_name"] != "GetImage Test" {
		t.Errorf("unexpected camera snapshot: %v", snapshot)
	}
}

func TestGetImageNotFound(t *testing.T) {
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

	imageID := uuid.NewString()

	_, err = db.GetImage(ctx, imageID)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows, got %v", err)
	}
}

func TestMarkImageUnavailable(t *testing.T) {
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

	var cameraID string

	err = db.pool.QueryRow(ctx, `
		INSERT INTO cameras (
			camera_name,
			rtsp_url,
			location,
			status,
			acquisition_interval
		)
		VALUES ($1, $2, $3, $4, INTERVAL '5 seconds')
		RETURNING camera_id::text
	`,
		"MarkImageUnavailable Test",
		"rtsp://localhost/test",
		"Test Location",
		"active",
	).Scan(&cameraID)
	if err != nil {
		t.Fatalf("insert test camera: %v", err)
	}

	imageID := uuid.NewString()
	imageReference := "frames/" + imageID + ".png"
	capturedAt := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

	defer func() {
		_, err := db.pool.Exec(ctx,
			`DELETE FROM images WHERE image_id = $1`,
			imageID,
		)
		if err != nil {
			t.Errorf("delete test image: %v", err)
		}

		_, err = db.pool.Exec(ctx,
			`DELETE FROM cameras WHERE camera_id = $1`,
			cameraID,
		)
		if err != nil {
			t.Errorf("delete test camera: %v", err)
		}
	}()

	err = db.CreateImage(ctx, imageID, imageReference, cameraID, capturedAt)
	if err != nil {
		t.Fatalf("create image: %v", err)
	}

	err = db.MarkImageUnavailable(ctx, imageID)
	if err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	image, err := db.GetImage(ctx, imageID)
	if err != nil {
		t.Fatalf("get image: %v", err)
	}

	if image.FileAvailable {
		t.Error("expected image file to be unavailable")
	}

	if image.ImageID != imageID {
		t.Errorf("expected image ID %q, got %q", imageID, image.ImageID)
	}

	if image.ImageReference != imageReference {
		t.Errorf(
			"expected image reference %q, got %q",
			imageReference,
			image.ImageReference,
		)
	}

	if image.CameraID != cameraID {
		t.Errorf("expected camera ID %q, got %q", cameraID, image.CameraID)
	}

	if !image.CapturedAt.Equal(capturedAt) {
		t.Errorf("expected captured_at %v, got %v", capturedAt, image.CapturedAt)
	}
}
func TestListImagesEligibleForRetention(t *testing.T) {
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

	var cameraID string

	err = db.pool.QueryRow(ctx, `
		INSERT INTO cameras (
			camera_name,
			rtsp_url,
			location,
			status,
			acquisition_interval
		)
		VALUES ($1, $2, $3, $4, INTERVAL '5 seconds')
		RETURNING camera_id::text
	`,
		"ListImagesEligibleForRetention Test",
		"rtsp://localhost/test",
		"Test Location",
		"active",
	).Scan(&cameraID)
	if err != nil {
		t.Fatalf("insert test camera: %v", err)
	}

	cutoff := time.Now().UTC().Truncate(time.Microsecond).Add(-24 * time.Hour)

	oldImageID := uuid.NewString()
	recentImageID := uuid.NewString()
	unavailableImageID := uuid.NewString()

	defer func() {
		_, err := db.pool.Exec(ctx, `
			DELETE FROM images
			WHERE image_id = ANY($1::uuid[])
		`, []string{oldImageID, recentImageID, unavailableImageID})
		if err != nil {
			t.Errorf("delete test images: %v", err)
		}

		_, err = db.pool.Exec(ctx,
			`DELETE FROM cameras WHERE camera_id = $1`,
			cameraID,
		)
		if err != nil {
			t.Errorf("delete test camera: %v", err)
		}
	}()

	tests := []struct {
		imageID    string
		capturedAt time.Time
	}{
		{oldImageID, cutoff.Add(-time.Hour)},
		{recentImageID, cutoff.Add(time.Hour)},
		{unavailableImageID, cutoff.Add(-2 * time.Hour)},
	}

	for _, test := range tests {
		err := db.CreateImage(
			ctx,
			test.imageID,
			"frames/"+test.imageID+".png",
			cameraID,
			test.capturedAt,
		)
		if err != nil {
			t.Fatalf("create test image %q: %v", test.imageID, err)
		}
	}

	err = db.MarkImageUnavailable(ctx, unavailableImageID)
	if err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	images, err := db.ListImagesEligibleForRetention(ctx, cutoff)
	if err != nil {
		t.Fatalf("list images eligible for retention: %v", err)
	}

	var foundOldImage bool

	for _, image := range images {
		switch image.ImageID {
		case oldImageID:
			foundOldImage = true

			if !image.FileAvailable {
				t.Error("expected eligible image file to be available")
			}

			if !image.CapturedAt.Equal(cutoff.Add(-time.Hour)) {
				t.Errorf(
					"expected captured_at %v, got %v",
					cutoff.Add(-time.Hour),
					image.CapturedAt,
				)
			}

			if image.ImageReference != "frames/"+oldImageID+".png" {
				t.Errorf("unexpected image reference: %q", image.ImageReference)
			}

		case recentImageID:
			t.Error("recent image should not be eligible for retention")

		case unavailableImageID:
			t.Error("unavailable image should not be eligible for retention")
		}
	}

	if !foundOldImage {
		t.Error("expected old image to be eligible for retention")
	}
}

// Tests retrieval of images from database
func TestListImages(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-images-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cameraA := createTestCamera(t, db, prefix+"camera-a")
	cameraB := createTestCamera(t, db, prefix+"camera-b")

	baseTime := time.Now().UTC().Truncate(time.Microsecond).Add(-4 * time.Hour)

	imageAOld := createTestImage(t, db, prefix, cameraA, baseTime)
	imageARecent := createTestImage(t, db, prefix, cameraA, baseTime.Add(time.Hour))
	imageAUnavailable := createTestImage(t, db, prefix, cameraA, baseTime.Add(2*time.Hour))
	imageBRecent := createTestImage(t, db, prefix, cameraB, baseTime.Add(3*time.Hour))

	if err := db.MarkImageUnavailable(ctx, imageAUnavailable); err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	from := baseTime.Add(time.Hour)
	to := baseTime.Add(3 * time.Hour)
	unavailable := false

	tests := []struct {
		name  string
		query ImageQuery
		want  []string
	}{
		{
			name: "image IDs",
			query: ImageQuery{
				ImageIDs: []string{imageAOld, imageBRecent},
			},
			want: []string{imageBRecent, imageAOld},
		},
		{
			name: "camera ID",
			query: ImageQuery{
				CameraID: cameraA,
			},
			want: []string{
				imageAUnavailable,
				imageARecent,
				imageAOld,
			},
		},
		{
			name: "capture time range",
			query: ImageQuery{
				CameraID: cameraA,
				From:     &from,
				To:       &to,
			},
			want: []string{imageAUnavailable, imageARecent},
		},
		{
			name: "file availability",
			query: ImageQuery{
				CameraID:      cameraA,
				FileAvailable: &unavailable,
			},
			want: []string{imageAUnavailable},
		},
		{
			name: "empty image IDs with other filters",
			query: ImageQuery{
				ImageIDs: []string{},
				CameraID: cameraA,
				From:     &from,
			},
			want: []string{
				imageAUnavailable,
				imageARecent,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			images, err := db.ListImages(ctx, test.query)
			if err != nil {
				t.Fatalf("list images: %v", err)
			}

			if len(images) != len(test.want) {
				t.Fatalf("expected %d images, got %d", len(test.want), len(images))
			}

			for i, expectedID := range test.want {
				if images[i].ImageID != expectedID {
					t.Errorf(
						"image %d: expected ID %q, got %q",
						i,
						expectedID,
						images[i].ImageID,
					)
				}
			}
		})
	}

	images, err := db.ListImages(ctx, ImageQuery{
		ImageIDs: []string{imageARecent},
	})
	if err != nil {
		t.Fatalf("list image metadata: %v", err)
	}

	if len(images) != 1 {
		t.Fatalf("expected 1 image, got %d", len(images))
	}

	image := images[0]

	if image.ImageReference != prefix+imageARecent+".png" {
		t.Errorf("expected image reference %q, got %q",
			prefix+imageARecent+".png", image.ImageReference)
	}

	if image.CameraID != cameraA {
		t.Errorf("expected camera ID %q, got %q", cameraA, image.CameraID)
	}

	if !image.CapturedAt.Equal(baseTime.Add(time.Hour)) {
		t.Errorf("expected captured_at %v, got %v",
			baseTime.Add(time.Hour), image.CapturedAt)
	}

	if !image.FileAvailable {
		t.Error("expected image file to be available")
	}

	if len(image.CameraSnapshot) == 0 {
		t.Error("expected camera snapshot")
	}
}
