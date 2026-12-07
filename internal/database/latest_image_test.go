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

	prefix := "latest-image-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cameraID := createTestCamera(t, db, prefix+"-Camera")
	otherCameraID := createTestCamera(t, db, prefix+"-OtherCamera")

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
			prefix+testImage.imageID+".png",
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
		t.Errorf("expected image ID %q, got %q", expectedLatestTieID, image.ImageID)
	}

	if image.CameraID != cameraID {
		t.Errorf("expected camera ID %q, got %q", cameraID, image.CameraID)
	}

	expectedReference := prefix + expectedLatestTieID + ".png"
	if image.ImageReference != expectedReference {
		t.Errorf("expected image reference %q, got %q", expectedReference, image.ImageReference)
	}

	expectedCapturedAt := baseTime.Add(time.Minute)
	if !image.CapturedAt.Equal(expectedCapturedAt) {
		t.Errorf("expected captured_at %v, got %v", expectedCapturedAt, image.CapturedAt)
	}

	if !image.FileAvailable {
		t.Error("expected returned image to be available")
	}
}

func TestGetLatestAvailableImageByCameraIDNoRows(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	prefix := "latest-image-empty-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cameraID := createTestCamera(t, db, prefix+"-Camera")

	capturedAt := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	imageID := createTestImage(t, db, prefix, cameraID, capturedAt)

	if err := db.MarkImageUnavailable(ctx, imageID); err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	_, err := db.GetLatestAvailableImageByCameraID(ctx, cameraID)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows, got %v", err)
	}
}
