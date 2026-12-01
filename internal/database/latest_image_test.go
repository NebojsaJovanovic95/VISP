package database

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestGetLatestAvailableImageByCameraID(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	ctx := context.Background()

	cameraID := createLatestImageTestCamera(t, db)
	otherCameraID := createLatestImageTestCamera(t, db)

	baseTime := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	// Create two images with identical capture timestamps.
	// The method should select the image with the larger UUID.
	tieID1 := uuid.NewString()
	tieID2 := uuid.NewString()

	expectedLatestTieID := tieID1
	otherTieID := tieID2

	if tieID2 > tieID1 {
		expectedLatestTieID = tieID2
		otherTieID = tieID1
	}

	images := []struct {
		imageID    string
		cameraID   string
		capturedAt time.Time
	}{
		{
			imageID:    uuid.NewString(),
			cameraID:   cameraID,
			capturedAt: baseTime,
		},
		{
			imageID:    expectedLatestTieID,
			cameraID:   cameraID,
			capturedAt: baseTime.Add(time.Minute),
		},
		{
			imageID:    otherTieID,
			cameraID:   cameraID,
			capturedAt: baseTime.Add(time.Minute),
		},
		{
			imageID:    uuid.NewString(),
			cameraID:   cameraID,
			capturedAt: baseTime.Add(2 * time.Minute),
		},
		{
			imageID:    uuid.NewString(),
			cameraID:   otherCameraID,
			capturedAt: baseTime.Add(3 * time.Minute),
		},
	}

	for _, testImage := range images {
		err := db.CreateImage(
			ctx,
			testImage.imageID,
			"frames/"+testImage.imageID+".png",
			testImage.cameraID,
			testImage.capturedAt,
		)
		if err != nil {
			t.Fatalf("create test image %s: %v", testImage.imageID, err)
		}
	}

	// Make the newest image for the requested camera unavailable.
	unavailableImageID := images[3].imageID

	if err := db.MarkImageUnavailable(ctx, unavailableImageID); err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	image, err := db.GetLatestAvailableImageByCameraID(ctx, cameraID)
	if err != nil {
		t.Fatalf("get latest available image: %v", err)
	}

	if image.ImageID != expectedLatestTieID {
		t.Errorf(
			"expected image ID %q, got %q",
			expectedLatestTieID,
			image.ImageID,
		)
	}

	if image.CameraID != cameraID {
		t.Errorf("expected camera ID %q, got %q", cameraID, image.CameraID)
	}

	expectedReference := "frames/" + expectedLatestTieID + ".png"
	if image.ImageReference != expectedReference {
		t.Errorf(
			"expected image reference %q, got %q",
			expectedReference,
			image.ImageReference,
		)
	}

	expectedCapturedAt := baseTime.Add(time.Minute)
	if !image.CapturedAt.Equal(expectedCapturedAt) {
		t.Errorf(
			"expected captured_at %v, got %v",
			expectedCapturedAt,
			image.CapturedAt,
		)
	}

	if !image.FileAvailable {
		t.Error("expected returned image to be available")
	}
}

func TestGetLatestAvailableImageByCameraIDNoRows(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	ctx := context.Background()

	cameraID := createLatestImageTestCamera(t, db)

	imageID := uuid.NewString()
	capturedAt := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	err := db.CreateImage(
		ctx,
		imageID,
		"frames/"+imageID+".png",
		cameraID,
		capturedAt,
	)
	if err != nil {
		t.Fatalf("create test image: %v", err)
	}

	err = db.MarkImageUnavailable(ctx, imageID)
	if err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	_, err = db.GetLatestAvailableImageByCameraID(ctx, cameraID)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows, got %v", err)
	}
}

// Test fixture helpers.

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
